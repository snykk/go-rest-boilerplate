//go:build integration

package app_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

// runJob runs the scheduled job name once.
func (f *fixture) runJob(t *testing.T, name string) {
	t.Helper()
	for _, job := range f.service.Jobs() {
		if job.Name == name {
			if err := job.Run(t.Context()); err != nil {
				t.Fatalf("%s = %v, want nil", name, err)
			}
			return
		}
	}
	t.Fatalf("no job is named %s", name)
}

// ageSession moves the expiry and the spending of the refresh token's session back by age.
func (f *fixture) ageSession(t *testing.T, refreshToken string, age time.Duration) {
	t.Helper()
	aged, err := f.deps.Pool.Exec(t.Context(),
		`UPDATE sessions SET expires_at = expires_at - $2::interval, spent_at = spent_at - $2::interval
		  WHERE token_hash = encode(sha256($1::bytea), 'hex')`, []byte(refreshToken), age)
	if err != nil || aged.RowsAffected() != 1 {
		t.Fatalf("age session = %v, %v; want one row", aged, err)
	}
}

// Cron takes the lease of every module's job, and gives them up when it stops, so another replica takes them at once.
func TestServiceCron(t *testing.T) {
	f := newFixture(t)
	leases := func() []string {
		t.Helper()
		rows, err := f.deps.Pool.Query(t.Context(), `SELECT name FROM leases WHERE expires_at > now() ORDER BY name`)
		if err != nil {
			t.Fatalf("select leases = %v, want nil", err)
		}
		names, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			t.Fatalf("select leases = %v, want nil", err)
		}
		return names
	}
	want := []string{"identity.session-cleanup"}
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	done := make(chan error, 1)

	go func() { done <- f.service.Cron().Run(ctx) }()
	for deadline := time.Now().Add(10 * time.Second); !slices.Equal(leases(), want); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("leases after 10s = %q, want %q", leases(), want)
		}
	}
	stop()

	if err := <-done; err != nil {
		t.Errorf("Cron = %v, want nil", err)
	}
	if held := leases(); len(held) != 0 {
		t.Errorf("leases after Cron stopped = %q, want none", held)
	}
}

// The job identity.session-cleanup removes the old sessions of a user who has stayed signed in for weeks. The user stays
// signed in, and a spent token that is not old still revokes the sign-in when it comes again.
func TestServiceSessionCleanup(t *testing.T) {
	const week, lifetime = 7 * 24 * time.Hour, 30 * 24 * time.Hour
	f := newFixture(t)
	f.provision(t, "ada@example.com", "correct-horse-1")
	refresh := func(token string) tokens {
		t.Helper()
		recorder := f.do("POST", "/v1/auth/refresh", refreshBody(token), "")
		wantStatus(t, recorder, 200, "refresh")
		return pairOf(t, recorder)
	}
	old := f.signIn(t, "ada@example.com", "correct-horse-1")
	recent := refresh(old.refresh)
	current := refresh(recent.refresh)
	f.ageSession(t, old.refresh, lifetime+week+time.Hour)
	f.ageSession(t, recent.refresh, lifetime+week-time.Hour)

	f.runJob(t, "identity.session-cleanup")

	var left int
	if err := f.deps.Pool.QueryRow(t.Context(), `SELECT count(*) FROM sessions`).Scan(&left); err != nil || left != 2 {
		t.Errorf("sessions after the job = %d, %v; want 2, nil", left, err)
	}
	wantProblem(t, f.do("POST", "/v1/auth/refresh", refreshBody(old.refresh), ""), 401, "invalid_token", "the old token")
	next := refresh(current.refresh)
	wantProblem(t, f.do("POST", "/v1/auth/refresh", refreshBody(recent.refresh), ""), 401, "invalid_token",
		"the recent token")
	wantProblem(t, f.do("POST", "/v1/auth/refresh", refreshBody(next.refresh), ""), 401, "invalid_token",
		"the newest token after the recent one came again")
}
