//go:build integration

package postgres_test

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/snykk/go-rest-boilerplate/internal/modules/identity/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/identity/gateway/postgres"
	"github.com/snykk/go-rest-boilerplate/internal/modules/identity/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/id"
	"github.com/snykk/go-rest-boilerplate/internal/platform/random"
)

const (
	// raceEmail is the email of the user the sign-in and the reset race for.
	raceEmail = "ada@example.com"
	// oldPassword is the password the user signs in with, and newPassword the one the reset sets.
	oldPassword = "correct horse"
	newPassword = "battery staple"
	// issuedAccessToken is the access token pausingTokens issues.
	issuedAccessToken = "access-token"
)

// Login and a password reset of the same user, run against each other on real tables, never leave a session
// the reset did not end. A reset that reaches the user while the sign-in holds the user's row lock waits for
// it, and then revokes the session the sign-in stored. A reset that commits while the sign-in compares the
// password replaces the hash the sign-in matched, so the sign-in is refused as domain.ErrInvalidCredentials,
// counting no failed sign-in and storing no session.
func TestLoginRace(t *testing.T) {
	tCases := []struct {
		name string
		// pause is where the sign-in waits while the reset runs.
		pause pausePoint
		// holdUntil returns once the reset has gone as far as the case lets it while the sign-in waits: to the
		// sign-in's row lock, or through its commit.
		holdUntil    func(t *testing.T, pool *pgxpool.Pool, reset *call)
		wantLoginErr error
		// wantPair is whether the sign-in returns issuedAccessToken and a refresh token.
		wantPair bool
		// wantSessions is how many sessions of the user are stored afterwards, live or not.
		wantSessions int
	}{
		{
			name:         "a reset that commits after the sign-in holds the user revokes the sign-in's session",
			pause:        inIssue,
			holdUntil:    func(t *testing.T, pool *pgxpool.Pool, _ *call) { waitForLockWaiter(t, pool) },
			wantPair:     true,
			wantSessions: 1,
		},
		{
			name:  "a reset that commits while the sign-in compares refuses the sign-in",
			pause: inCompare,
			holdUntil: func(t *testing.T, _ *pgxpool.Pool, reset *call) {
				reset.awaitReturn(t, "ResetPassword")
			},
			wantLoginErr: domain.ErrInvalidCredentials,
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newRaceFixture(t, tc.pause)
			ctx := t.Context()
			token := f.resetToken(t)

			var pair usecase.TokenPair
			signIn := f.start(func() (err error) {
				pair, err = f.useCase.Login(ctx, raceEmail, oldPassword)
				return err
			})
			f.gate.awaitReached(t, signIn)
			reset := f.start(func() error { return f.useCase.ResetPassword(ctx, token, newPassword) })
			tc.holdUntil(t, f.pool, reset)
			f.gate.open()

			if err := reset.wait(); err != nil {
				t.Fatalf("ResetPassword = %v, want nil", err)
			}
			if err := signIn.wait(); !errors.Is(err, tc.wantLoginErr) {
				t.Fatalf("Login = %v, want %v", err, tc.wantLoginErr)
			}
			if tc.wantPair && (pair.AccessToken != issuedAccessToken || pair.RefreshToken == "") {
				t.Errorf("Login = access token %q, refresh token %q; want %q and a refresh token",
					pair.AccessToken, pair.RefreshToken, issuedAccessToken)
			}
			stored, err := postgres.NewUserRepo(f.pool).ByID(ctx, f.userID)
			if err != nil {
				t.Fatalf("ByID = %v", err)
			}
			if got := stored.FailedLogins(); got != 0 {
				t.Errorf("FailedLogins() after the race = %d, want 0", got)
			}
			if got := sessionCount(t, f.pool, f.userID); got != tc.wantSessions {
				t.Errorf("sessions of the user after the race = %d, want %d", got, tc.wantSessions)
			}
			if got := liveTokens(t, f.pool, baseTime); len(got) != 0 {
				t.Errorf("live sessions after the race = %v, want none", got)
			}
		})
	}
}

// raceFixture runs the identity use cases on the tables of a database of its own, which holds one verified
// user, raceEmail, whose password is oldPassword. The use cases hash a password with fakeHash, issue
// issuedAccessToken, and pause a sign-in with oldPassword at gate. Their settings let nothing expire during a
// test, and one wrong password lock no account. Every call started with start has returned before the test
// ends.
type raceFixture struct {
	pool    *pgxpool.Pool
	userID  string
	mail    *recordingMail
	gate    *gate
	useCase *usecase.UserUsecase
	running sync.WaitGroup
}

func newRaceFixture(t *testing.T, pause pausePoint) *raceFixture {
	t.Helper()
	pool := newPool(t)
	user := storeUser(t, pool, raceEmail)
	_, err := postgres.NewUserRepo(pool).Update(t.Context(), user.ID(), func(stored *domain.User) error {
		stored.Verify(baseTime)
		stored.SetPasswordHash(fakeHash(oldPassword), baseTime)
		return nil
	})
	if err != nil {
		t.Fatalf("Update = %v", err)
	}

	settings := usecase.Settings{
		AccessTTL:      15 * time.Minute,
		RefreshTTL:     24 * time.Hour,
		CodeTTL:        time.Hour,
		ResetTTL:       time.Hour,
		ReuseGrace:     10 * time.Second,
		Lockout:        15 * time.Minute,
		CodeAttempts:   5,
		LoginAttempts:  5,
		ResendCooldown: time.Minute,
	}
	f := &raceFixture{
		pool:   pool,
		userID: user.ID(),
		mail:   &recordingMail{},
		gate:   newGate(pause),
	}
	f.useCase = usecase.NewUserUsecase(usecase.UserDeps{
		Users:         postgres.NewUserRepo(pool),
		Verifications: postgres.NewVerificationRepo(pool),
		Resets:        postgres.NewResetRepo(pool),
		Sessions:      postgres.NewSessionRepo(pool),
		UnitOfWork:    postgres.NewUnitOfWork(pool),
		Hasher: pausingHasher{
			password: oldPassword,
			gate:     f.gate,
		},
		Tokens: pausingTokens{
			gate: f.gate,
			ttl:  settings.AccessTTL,
		},
		Random:   random.Generator{},
		Mail:     f.mail,
		Clock:    fixedClock{},
		IDs:      id.Generator{},
		Settings: settings,
		Log:      slog.New(slog.DiscardHandler),
	})
	t.Cleanup(func() {
		f.gate.open()
		f.running.Wait()
	})
	return f
}

// resetToken asks for a password reset of the fixture's user and returns the token mailed for it.
func (f *raceFixture) resetToken(t *testing.T) string {
	t.Helper()
	if err := f.useCase.ForgotPassword(t.Context(), raceEmail); err != nil {
		t.Fatalf("ForgotPassword = %v", err)
	}
	if got := len(f.mail.resetTokens); got != 1 {
		t.Fatalf("reset tokens mailed = %d, want 1", got)
	}
	return f.mail.resetTokens[0]
}

// start runs function in a goroutine of its own and returns the call, whose wait gives what function returned.
func (f *raceFixture) start(function func() error) *call {
	c := &call{done: make(chan struct{})}
	f.running.Go(func() {
		defer close(c.done)
		c.err = function()
	})
	return c
}

// call is a function running in a goroutine of its own.
type call struct {
	done chan struct{}
	err  error
}

// wait returns the function's error once the function has returned.
func (c *call) wait() error {
	<-c.done
	return c.err
}

// awaitReturn returns once the function has returned, and fails the test, naming the function as name, when it
// has not returned within five seconds while the sign-in was held.
func (c *call) awaitReturn(t *testing.T, name string) {
	t.Helper()
	select {
	case <-c.done:
	case <-time.After(5 * time.Second):
		t.Fatalf("%s did not return within five seconds while the sign-in was held", name)
	}
}

// pausePoint is a point of a sign-in where a gate can hold it.
type pausePoint int

const (
	// inCompare is in the hasher's Compare of the sign-in's password, once it compared, before any unit of work.
	inCompare pausePoint = iota
	// inIssue is in Tokens.Issue, inside the unit of work that holds the user's row lock.
	inIssue
)

// gate holds a sign-in at one point until the test opens it.
type gate struct {
	at      pausePoint
	reached chan struct{}
	opened  chan struct{}
	open    func()
}

// newGate returns a closed gate at the point at. Its open opens it, and may be called more than once.
func newGate(at pausePoint) *gate {
	opened := make(chan struct{})
	return &gate{
		at:      at,
		reached: make(chan struct{}, 1),
		opened:  opened,
		open:    sync.OnceFunc(func() { close(opened) }),
	}
}

// pause returns at once at any point but the gate's. At the gate's point it reports that the sign-in reached
// the gate, then returns once the gate is open.
func (g *gate) pause(point pausePoint) {
	if point != g.at {
		return
	}
	select {
	case g.reached <- struct{}{}:
	default:
	}
	<-g.opened
}

// awaitReached returns once the sign-in has reached the gate, and fails the test when signIn returns first.
func (g *gate) awaitReached(t *testing.T, signIn *call) {
	t.Helper()
	select {
	case <-g.reached:
	case <-signIn.done:
		t.Fatalf("Login = %v before it reached the gate, want it held there", signIn.err)
	}
}

// fakeHash is the hash pausingHasher makes of password.
func fakeHash(password string) string {
	return "hash-of-" + password
}

// pausingHasher hashes a password with fakeHash. Its Compare of password, the sign-in's, pauses at gate once
// it compared; it never pauses for another password.
type pausingHasher struct {
	password string
	gate     *gate
}

func (h pausingHasher) Hash(password string) (string, error) {
	return fakeHash(password), nil
}

func (h pausingHasher) Compare(hash, password string) bool {
	match := hash == fakeHash(password)
	if password == h.password {
		h.gate.pause(inCompare)
	}
	return match
}

func (h pausingHasher) CompareDummy(string) {}

// pausingTokens issues issuedAccessToken for every user, expiring ttl after baseTime, after a pause at gate.
type pausingTokens struct {
	gate *gate
	ttl  time.Duration
}

func (p pausingTokens) Issue(string, []string) (string, time.Time, error) {
	p.gate.pause(inIssue)
	return issuedAccessToken, baseTime.Add(p.ttl), nil
}

// recordingMail sends nothing and keeps the password reset tokens it is given, in order. The test reads them
// only while no use case runs.
type recordingMail struct {
	resetTokens []string
}

func (m *recordingMail) Verification(context.Context, domain.Email, string) {}

func (m *recordingMail) PasswordReset(_ context.Context, _ domain.Email, token string) {
	m.resetTokens = append(m.resetTokens, token)
}

// fixedClock always answers baseTime.
type fixedClock struct{}

func (fixedClock) Now() time.Time { return baseTime }

// sessionCount returns how many sessions of the user pool holds, live or not.
func sessionCount(t *testing.T, pool *pgxpool.Pool, userID string) int {
	t.Helper()
	var count int
	err := pool.QueryRow(t.Context(), `SELECT count(*) FROM sessions WHERE user_id = $1`, userID).Scan(&count)
	if err != nil {
		t.Fatalf("count sessions = %v", err)
	}
	return count
}
