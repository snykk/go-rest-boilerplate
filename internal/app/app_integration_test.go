//go:build integration

package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	goredis "github.com/redis/go-redis/v9"
	"golang.org/x/crypto/bcrypt"

	"github.com/snykk/go-rest-boilerplate/internal/app"
	"github.com/snykk/go-rest-boilerplate/internal/modules/account"
	"github.com/snykk/go-rest-boilerplate/internal/modules/account/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/account/usecase"
	platformconfig "github.com/snykk/go-rest-boilerplate/internal/platform/config"
	"github.com/snykk/go-rest-boilerplate/internal/platform/lifecycle"
	"github.com/snykk/go-rest-boilerplate/internal/platform/logger"
	"github.com/snykk/go-rest-boilerplate/internal/platform/mailer"
	"github.com/snykk/go-rest-boilerplate/internal/platform/ratelimit"
	"github.com/snykk/go-rest-boilerplate/internal/platform/telemetry"
	"github.com/snykk/go-rest-boilerplate/internal/testenv"
	"github.com/snykk/go-rest-boilerplate/migrations"
)

const adminToken = "0123456789abcdef0123456789abcdef"

var (
	// codePattern finds the verification code in the text of its message.
	codePattern = regexp.MustCompile(`\b\d{6}\b`)
	// tokenPattern finds the password reset token, on a line of its own, in the text of its message.
	tokenPattern = regexp.MustCompile(`(?m)^[A-Za-z0-9_-]{43}$`)
)

// redisURL returns the URL of client's server and database.
func redisURL(client *goredis.Client) string {
	options := client.Options()
	return fmt.Sprintf("redis://%s/%d", options.Addr, options.DB)
}

// fixture is the application's handler on a database and a Redis database of its own, built as the server builds it
// except that its mail is recorded, its passwords are hashed at bcrypt's lowest cost, and its rate limits are far above
// what a test sends, with the logs and the log level for the test to read. Its account module provisions the accounts
// no endpoint creates.
type fixture struct {
	config  app.Config
	deps    app.Deps
	logs    *bytes.Buffer
	level   *slog.LevelVar
	mail    *mailer.Recorder
	account *account.Module
	service *app.Service
	handler http.Handler
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	pool := testenv.Postgres(t, migrations.FS)
	config, err := app.LoadConfig(env(map[string]string{
		"DATABASE_URL":             "postgres://unused", // the pool comes from testenv
		"REDIS_URL":                "redis://unused",    // the client comes from testenv
		"ADMIN_TOKEN":              adminToken,
		"RATE_LIMIT_PUBLIC":        "1000/s",
		"RATE_LIMIT_LOGIN":         "1000/s",
		"RATE_LIMIT_CHECKOUT":      "1000/s",
		"RATE_LIMIT_PAYMENT":       "1000/s",
		"STREAM_CLAIM_IDLE":        "1s", // also how long a consumer takes to stop
		"STREAM_HANDLER_TIMEOUT":   "900ms",
		"ACCOUNT_JWT_SECRET":       jwtSecret,
		"ACCOUNT_BCRYPT_COST":      "10",
		"PAYMENT_PROVIDER_API_KEY": providerKey,
		"PAYMENT_WEBHOOK_SECRET":   webhookSecret,
	}))
	if err != nil {
		t.Fatalf("LoadConfig = %v", err)
	}
	config.Account.BcryptCost = bcrypt.MinCost
	providers, err := telemetry.New(t.Context(), telemetry.Config{
		Service:     "test",
		SampleRatio: 1,
	})
	if err != nil {
		t.Fatalf("telemetry.New = %v", err)
	}

	f := &fixture{
		config: config,
		logs:   &bytes.Buffer{},
		level:  new(slog.LevelVar),
		mail:   &mailer.Recorder{},
	}
	log, err := logger.New(f.logs, logger.Options{
		Level:  f.level,
		Format: "json",
	})
	if err != nil {
		t.Fatalf("logger.New = %v", err)
	}
	f.deps = app.Deps{
		Log:       log,
		Level:     f.level,
		Pool:      pool,
		Redis:     testenv.Redis(t),
		Telemetry: providers,
		Mail:      f.mail,
		Sender:    f.mail,
	}
	f.service = newService(t, config, f.deps)
	f.handler = f.service.Handler()
	f.account = newAccount(t, config, f.deps)
	return f
}

func newService(t *testing.T, config app.Config, deps app.Deps) *app.Service {
	t.Helper()
	service, err := app.NewService(config, deps)
	if err != nil {
		t.Fatalf("NewService = %v", err)
	}
	return service
}

func newAccount(t *testing.T, config app.Config, deps app.Deps) *account.Module {
	t.Helper()
	module, err := app.NewAccount(config, deps)
	if err != nil {
		t.Fatalf("NewAccount = %v", err)
	}
	return module
}

// send sends one request with header to handler and records the response.
func send(handler http.Handler, method, target, body string, header map[string]string) *httptest.ResponseRecorder {
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(method, target, strings.NewReader(body))
	for key, value := range header {
		request.Header.Set(key, value)
	}
	handler.ServeHTTP(recorder, request)
	return recorder
}

// do sends one request to the fixture's handler, with token as its bearer token unless token is "".
func (f *fixture) do(method, target, body, token string) *httptest.ResponseRecorder {
	var header map[string]string
	if token != "" {
		header = map[string]string{"Authorization": "Bearer " + token}
	}
	return send(f.handler, method, target, body, header)
}

// provision creates a verified account with roles, as only an operator can, and returns its user ID.
func (f *fixture) provision(t *testing.T, email, password string, roles ...string) string {
	t.Helper()
	user, err := f.account.Provision(t.Context(), usecase.ProvisionInput{
		Email:       email,
		Password:    password,
		DisplayName: "Test user",
		Roles:       roles,
	})
	if err != nil {
		t.Fatalf("Provision(%s) = %v", email, err)
	}
	return user.ID
}

// tokens is a token pair as the API returned it.
type tokens struct {
	access  string
	refresh string
}

// signIn signs in through POST /v1/auth/login and returns the pair.
func (f *fixture) signIn(t *testing.T, email, password string) tokens {
	t.Helper()
	recorder := f.do("POST", "/v1/auth/login", credentials(email, password), "")
	wantStatus(t, recorder, 200, "sign in as "+email)
	return pairOf(t, recorder)
}

// mailed returns the text of the latest message of kind sent to email.
func (f *fixture) mailed(t *testing.T, email, kind string) string {
	t.Helper()
	messages := f.mail.Messages()
	for _, message := range slices.Backward(messages) {
		if message.To == email && message.Kind == kind {
			return message.Text
		}
	}
	t.Fatalf("no %s message to %s among %d", kind, email, len(messages))
	return ""
}

// wantMailed fails the test unless count messages of kind were sent to email.
func (f *fixture) wantMailed(t *testing.T, email, kind, step string, count int) {
	t.Helper()
	sent := 0
	for _, message := range f.mail.Messages() {
		if message.To == email && message.Kind == kind {
			sent++
		}
	}
	if sent != count {
		t.Errorf("%s: %s messages = %d, want %d", step, kind, sent, count)
	}
}

// logRecord returns the first line of logs that holds text, or "" when none does.
func logRecord(logs, text string) string {
	for line := range strings.Lines(logs) {
		if strings.Contains(line, text) {
			return line
		}
	}
	return ""
}

// routeRecords returns the access records in logs of route, such as "POST /v1/auth/login", in order. It fails
// the test, and goes on, when logs hold none.
func routeRecords(t *testing.T, logs, route string) []accessRecord {
	t.Helper()
	var records []accessRecord
	for _, record := range accessRecords(t, logs) {
		if record.Route == route {
			records = append(records, record)
		}
	}
	if len(records) == 0 {
		t.Errorf("access records of %s = 0, want at least 1", route)
	}
	return records
}

func credentials(email, password string) string {
	return `{"email":"` + email + `","password":"` + password + `"}`
}

func refreshBody(refreshToken string) string {
	return `{"refresh_token":"` + refreshToken + `"}`
}

func pairOf(t *testing.T, recorder *httptest.ResponseRecorder) tokens {
	t.Helper()
	access, _ := field(t, recorder, "access_token").(string)
	refresh, _ := field(t, recorder, "refresh_token").(string)
	if access == "" || refresh == "" || field(t, recorder, "token_type") != "Bearer" {
		t.Fatalf("body %s, want a Bearer token pair", recorder.Body)
	}
	return tokens{access: access, refresh: refresh}
}

func field(t *testing.T, recorder *httptest.ResponseRecorder, key string) any {
	t.Helper()
	var decoded map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &decoded); err != nil {
		t.Fatalf("body %s is not JSON: %v", recorder.Body, err)
	}
	return decoded[key]
}

func wantStatus(t *testing.T, recorder *httptest.ResponseRecorder, want int, step string) {
	t.Helper()
	if recorder.Code != want {
		t.Fatalf("%s: status = %d, want %d; body %s", step, recorder.Code, want, recorder.Body)
	}
}

func wantProblem(t *testing.T, recorder *httptest.ResponseRecorder, status int, code, step string) {
	t.Helper()
	wantStatus(t, recorder, status, step)
	if contentType := recorder.Header().Get("Content-Type"); contentType != "application/problem+json" ||
		field(t, recorder, "code") != code {
		t.Errorf("%s: %s %s, want an application/problem+json %s problem", step, contentType, recorder.Body, code)
	}
}

// NewService serves the application end to end on a real database and Redis: the article lifecycle, whose write
// routes only staff may call; the account flows from registration to sign-out, concurrent refreshes and the reuse
// of a spent refresh token, password resets and lockouts, with no password, verification code or token reaching
// the logs; request IDs that follow the caller's trace; readiness that checks the database and Redis; a Swagger UI
// that can load its scripts; and an operator endpoint for the log level that exists only with an admin token and
// requires it.
func TestNewService(t *testing.T) {
	f := newFixture(t)

	f.provision(t, "staff@example.com", "staff-password", contract.RoleCustomer, contract.RoleStaff)
	articleLifecycle(t, f, f.signIn(t, "staff@example.com", "staff-password").access)
	t.Run("only staff write the news", func(t *testing.T) { newsWriters(t, f) })
	t.Run("a user registers, verifies, signs in and out", func(t *testing.T) { signUpAndOut(t, f) })
	t.Run("an unverified user cannot sign in", func(t *testing.T) { unverifiedSignIn(t, f) })
	t.Run("one of twenty concurrent refreshes wins, and a reuse after the grace revokes them all",
		func(t *testing.T) { refreshRotation(t, f) })
	t.Run("a forgotten password is reset", func(t *testing.T) { passwordReset(t, f) })
	t.Run("a signed-in user changes the password", func(t *testing.T) { passwordChange(t, f) })
	t.Run("wrong passwords lock the account", func(t *testing.T) { lockout(t, f) })
	t.Run("once a concurrent attempt locks the account, the right password gets the answer of a wrong one",
		func(t *testing.T) { lockedMidway(t, f) })
	t.Run("a code or a reset token asked for again within the cooldown gets the same answer and no mail",
		func(t *testing.T) { resendCooldown(t, f) })
	t.Run("a code guessed at too often still holds the cooldown", func(t *testing.T) { exhaustedCode(t, f) })
	t.Run("an unknown email gets the same answer and no mail", func(t *testing.T) { unknownEmail(t, f) })

	logs := f.logs.String()
	passwords := []string{
		"correct-horse-1", "correct-horse-2", "correct-horse-3", "correct-horse-4", "correct-horse-5",
		"old-password-1", "new-password-1", "old-password-2", "new-password-2", "new-password-4",
		"wrong-password", "right-password", "wrong-password-1", "wrong-password-2", "wrong-password-3",
	}
	for _, password := range passwords {
		if line := logRecord(logs, password); line != "" {
			t.Errorf("record = %s, want no %q in it", line, password)
		}
	}

	platformRoutes(t, f)
}

// newsWriters tries to create an article as a customer and with no token.
func newsWriters(t *testing.T, f *fixture) {
	const body = `{"slug":"not-staff","title":"Hello"}`
	f.provision(t, "reader@example.com", "reader-password", contract.RoleCustomer)
	customer := f.signIn(t, "reader@example.com", "reader-password").access

	wantProblem(t, f.do("POST", "/v1/articles", body, customer), 403, "forbidden", "create as a customer")
	wantProblem(t, f.do("POST", "/v1/articles", body, ""), 401, "unauthenticated", "create with no token")
}

// articleLifecycle creates, reads, publishes and deletes an article, sending writer as the bearer token of every
// request on the write routes.
func articleLifecycle(t *testing.T, f *fixture, writer string) {
	recorder := f.do("POST", "/v1/articles", `{"slug":"hello-world","title":"Hello","body":"Text"}`, writer)
	wantStatus(t, recorder, 201, "create")
	if recorder.Header().Get("X-Request-ID") == "" {
		t.Error("create: X-Request-ID is missing")
	}
	id := field(t, recorder, "id").(string)
	created := recorder.Body.String()
	if location := recorder.Header().Get("Location"); location != "/v1/articles/drafts/"+id {
		t.Errorf("create: Location = %q, want the draft's URL", location)
	}
	if got := f.do("GET", recorder.Header().Get("Location"), "", writer).Body.String(); got != created {
		t.Errorf("get the draft at Location = %s, want the article as create returned it: %s", got, created)
	}
	wantProblem(t, f.do("GET", "/v1/articles/"+id, "", ""), 404, "not_found", "a draft on the public routes")
	if total := field(t, f.do("GET", "/v1/articles?status=draft", "", ""), "total"); total != float64(0) {
		t.Errorf("public list with a draft stored: total = %v, want 0", total)
	}
	if total := field(t, f.do("GET", "/v1/articles/drafts", "", writer), "total"); total != float64(1) {
		t.Errorf("drafts list: total = %v, want 1", total)
	}

	wantStatus(t, f.do("POST", "/v1/articles", `{"slug":"hello-world","title":"Again"}`, writer), 409,
		"create with a used slug")
	wantProblem(t, f.do("POST", "/v1/articles", `{"slug":"nul","title":"t","body":"a\u0000b"}`, writer), 422,
		"invalid_body", "create with a NUL character in the body")
	wantProblem(t, f.do("GET", "/v1/nope", "", ""), 404, "not_found", "a path no route matches")
	recorder = f.do("PUT", "/v1/articles/"+id, "", writer)
	wantProblem(t, recorder, 405, "method_not_allowed", "a method the route does not take")
	if allow := recorder.Header().Get("Allow"); !strings.Contains(allow, "PATCH") {
		t.Errorf("a method the route does not take: Allow = %q, want it to list PATCH", allow)
	}

	recorder = f.do("POST", "/v1/articles/"+id+"/publish", "", writer)
	wantStatus(t, recorder, 200, "publish")
	if field(t, recorder, "status") != "published" || field(t, recorder, "published_at") == nil {
		t.Errorf("publish: body %s, want a published article with published_at", recorder.Body)
	}
	wantStatus(t, f.do("GET", "/v1/articles/"+id, "", ""), 200, "get after publish")
	wantProblem(t, f.do("GET", "/v1/articles/drafts/"+id, "", writer), 404, "not_found",
		"a published article on the drafts routes")

	wantStatus(t, f.do("PATCH", "/v1/articles/"+id, `{"slug":"renamed"}`, writer), 409, "rename a published slug")
	if total := field(t, f.do("GET", "/v1/articles", "", ""), "total"); total != float64(1) {
		t.Errorf("list published: total = %v, want 1", total)
	}
	wantStatus(t, f.do("DELETE", "/v1/articles/"+id, "", writer), 204, "delete")
	wantStatus(t, f.do("GET", "/v1/articles/"+id, "", ""), 404, "get after delete")
}

func signUpAndOut(t *testing.T, f *fixture) {
	const email, password = "ada@example.com", "correct-horse-1"
	recorder := f.do("POST", "/v1/auth/register",
		`{"email":"`+email+`","password":"`+password+`","display_name":"Ada"}`, "")
	wantStatus(t, recorder, 201, "register")
	if field(t, recorder, "email") != email || field(t, recorder, "verified") != false {
		t.Errorf("register: body %s, want an unverified %s", recorder.Body, email)
	}
	wantProblem(t, f.do("POST", "/v1/auth/register",
		`{"email":"ADA@example.com","password":"`+password+`","display_name":"Twin"}`, ""), 409, "email_taken",
		"register an email in another case")

	code := codePattern.FindString(f.mailed(t, email, "account.verification"))
	wantStatus(t, f.do("POST", "/v1/auth/verification", `{"email":"`+email+`","code":"`+code+`"}`, ""), 204,
		"verify with the mailed code")
	signedIn := f.signIn(t, email, password)

	recorder = f.do("GET", "/v1/users/me", "", signedIn.access)
	wantStatus(t, recorder, 200, "profile")
	if field(t, recorder, "email") != email || field(t, recorder, "verified") != true {
		t.Errorf("profile: body %s, want a verified %s", recorder.Body, email)
	}
	wantProblem(t, f.do("GET", "/v1/users/me", "", ""), 401, "unauthenticated", "profile without a token")

	recorder = f.do("POST", "/v1/auth/refresh", refreshBody(signedIn.refresh), "")
	wantStatus(t, recorder, 200, "refresh")
	refreshed := pairOf(t, recorder)
	wantStatus(t, f.do("POST", "/v1/auth/logout", refreshBody(refreshed.refresh), ""), 204, "logout")
	wantProblem(t, f.do("POST", "/v1/auth/refresh", refreshBody(refreshed.refresh), ""), 401, "invalid_token",
		"refresh after logout")

	var bodies []string
	for _, record := range routeRecords(t, f.logs.String(), "POST /v1/auth/verification") {
		if strings.Contains(record.Request.Body, `"email":"`+email+`"`) {
			bodies = append(bodies, record.Request.Body)
		}
	}
	if want := []string{`{"email":"` + email + `","code":"[REDACTED]"}`}; !slices.Equal(bodies, want) {
		t.Errorf("verify: request.body of the access records = %s, want %s", bodies, want)
	}
}

func unverifiedSignIn(t *testing.T, f *fixture) {
	const email, password = "bob@example.com", "correct-horse-2"
	wantStatus(t, f.do("POST", "/v1/auth/register",
		`{"email":"`+email+`","password":"`+password+`","display_name":"Bob"}`, ""), 201, "register")
	wantProblem(t, f.do("POST", "/v1/auth/login", credentials(email, password), ""), 403, "email_not_verified",
		"sign in before verifying")

	code := codePattern.FindString(f.mailed(t, email, "account.verification"))
	wrong := `{"email":"` + email + `","code":"` + otherCode(code) + `"}`
	for attempt := range 5 {
		wantProblem(t, f.do("POST", "/v1/auth/verification", wrong, ""), 422, "invalid_code",
			fmt.Sprintf("wrong code %d", attempt+1))
	}
	wantProblem(t, f.do("POST", "/v1/auth/verification", `{"email":"`+email+`","code":"`+code+`"}`, ""), 422,
		"too_many_attempts", "the right code after five wrong ones")

	redacted := `{"email":"` + email + `","code":"[REDACTED]"}`
	var codes []string
	for _, record := range routeRecords(t, f.logs.String(), "POST /v1/auth/verification") {
		if !strings.Contains(record.Request.Body, `"email":"`+email+`"`) {
			continue
		}
		codes = append(codes, record.Code)
		if record.Status != 422 || record.Request.Body != redacted {
			t.Errorf("verify: status = %d, request.body = %s; want 422, %s", record.Status, record.Request.Body,
				redacted)
		}
	}
	if want := append(slices.Repeat([]string{"invalid_code"}, 5), "too_many_attempts"); !slices.Equal(codes, want) {
		t.Errorf("verify: code of the access records = %v, want %v", codes, want)
	}
}

// otherCode returns a six-digit code that is not code.
func otherCode(code string) string {
	if code == "000000" {
		return "000001"
	}
	return "000000"
}

func refreshRotation(t *testing.T, f *fixture) {
	const email = "carol@example.com"
	userID := f.provision(t, email, "correct-horse-3", contract.RoleCustomer)
	signedIn := f.signIn(t, email, "correct-horse-3")

	recorders := make([]*httptest.ResponseRecorder, 20)
	var refreshing sync.WaitGroup
	for i := range recorders {
		refreshing.Go(func() { recorders[i] = f.do("POST", "/v1/auth/refresh", refreshBody(signedIn.refresh), "") })
	}
	refreshing.Wait()

	var winners []*httptest.ResponseRecorder
	for _, recorder := range recorders {
		switch recorder.Code {
		case 200:
			winners = append(winners, recorder)
		case 401:
			wantProblem(t, recorder, 401, "invalid_token", "a refresh that lost")
		default:
			t.Errorf("a concurrent refresh: status = %d, want 200 or 401; body %s", recorder.Code, recorder.Body)
		}
	}
	if len(winners) != 1 {
		t.Fatalf("concurrent refreshes: %d answered 200, want exactly 1", len(winners))
	}
	winner := pairOf(t, winners[0])
	recorder := f.do("POST", "/v1/auth/refresh", refreshBody(winner.refresh), "")
	wantStatus(t, recorder, 200, "refresh with the winner's token")
	newest := pairOf(t, recorder)

	config := f.config
	config.Account.RefreshReuseGrace = time.Millisecond
	shortGrace := newService(t, config, f.deps).Handler()
	time.Sleep(10 * config.Account.RefreshReuseGrace)
	wantProblem(t, send(shortGrace, "POST", "/v1/auth/refresh", refreshBody(signedIn.refresh), nil), 401,
		"invalid_token", "the first token again after the grace")
	wantProblem(t, f.do("POST", "/v1/auth/refresh", refreshBody(newest.refresh), ""), 401, "invalid_token",
		"the winner's newest token after the reuse")

	logs := f.logs.String()
	reuse := logRecord(logs, `"event":"refresh_reused"`)
	if !strings.Contains(reuse, `"user_id":"`+userID+`"`) || strings.Contains(reuse, email) {
		t.Errorf("reuse: security event = %q, want refresh_reused with user_id %s and no email", reuse, userID)
	}
	for _, record := range routeRecords(t, logs, "POST /v1/auth/refresh") {
		if want := `"refresh_token":"[REDACTED]"`; !strings.Contains(record.Request.Body, want) {
			t.Errorf("refresh: request.body = %s, want %s in it", record.Request.Body, want)
		}
	}
	for _, token := range []string{signedIn.refresh, winner.refresh, newest.refresh} {
		if line := logRecord(logs, token); line != "" {
			t.Errorf("record = %s, want no %q in it", line, token)
		}
	}
}

func passwordReset(t *testing.T, f *fixture) {
	const email = "dan@example.com"
	f.provision(t, email, "old-password-1", contract.RoleCustomer)
	before := f.signIn(t, email, "old-password-1")

	wantStatus(t, f.do("POST", "/v1/auth/password/forgot", `{"email":"`+email+`"}`, ""), 202, "forgot")
	token := tokenPattern.FindString(f.mailed(t, email, "account.password_reset"))
	reset := `{"token":"` + token + `","password":"new-password-1"}`
	wantStatus(t, f.do("POST", "/v1/auth/password/reset", reset, ""), 204, "reset with the mailed token")
	wantProblem(t, f.do("POST", "/v1/auth/password/reset", reset, ""), 422, "invalid_token", "reset twice")

	wantProblem(t, f.do("POST", "/v1/auth/refresh", refreshBody(before.refresh), ""), 401, "invalid_token",
		"refresh with a token from before the reset")
	wantProblem(t, f.do("POST", "/v1/auth/login", credentials(email, "old-password-1"), ""), 401,
		"invalid_credentials", "sign in with the old password")
	f.signIn(t, email, "new-password-1")

	logs := f.logs.String()
	for _, record := range routeRecords(t, logs, "POST /v1/auth/password/reset") {
		if want := `{"token":"[REDACTED]","password":"[REDACTED]"}`; record.Request.Body != want {
			t.Errorf("reset: request.body = %s, want %s", record.Request.Body, want)
		}
	}
	for _, secret := range []string{token, "new-password-1"} {
		if line := logRecord(logs, secret); line != "" {
			t.Errorf("record = %s, want no %q in it", line, secret)
		}
	}
}

func passwordChange(t *testing.T, f *fixture) {
	const email = "erin@example.com"
	f.provision(t, email, "old-password-2", contract.RoleCustomer)
	before := f.signIn(t, email, "old-password-2")

	wantProblem(t, f.do("POST", "/v1/auth/password/change",
		`{"current_password":"wrong-password","new_password":"new-password-2"}`, before.access), 401,
		"invalid_credentials", "change with a wrong current password")
	recorder := f.do("POST", "/v1/auth/password/change",
		`{"current_password":"old-password-2","new_password":"new-password-2"}`, before.access)
	wantStatus(t, recorder, 200, "change")
	after := pairOf(t, recorder)

	wantProblem(t, f.do("POST", "/v1/auth/refresh", refreshBody(before.refresh), ""), 401, "invalid_token",
		"refresh with a token from before the change")
	wantStatus(t, f.do("POST", "/v1/auth/refresh", refreshBody(after.refresh), ""), 200,
		"refresh with the token of the change")
	f.signIn(t, email, "new-password-2")
}

func lockout(t *testing.T, f *fixture) {
	const email = "frank@example.com"
	userID := f.provision(t, email, "right-password", contract.RoleCustomer)

	for attempt := range 5 {
		wantProblem(t, f.do("POST", "/v1/auth/login", credentials(email, "wrong-password"), ""), 401,
			"invalid_credentials", fmt.Sprintf("wrong password %d", attempt+1))
	}
	wantProblem(t, f.do("POST", "/v1/auth/login", credentials(email, "right-password"), ""), 423, "account_locked",
		"the right password after five wrong ones")

	logs := f.logs.String()
	locked := logRecord(logs, `"event":"account_locked"`)
	if !strings.Contains(locked, `"user_id":"`+userID+`"`) || strings.Contains(locked, email) {
		t.Errorf("lockout: security event = %q, want account_locked with user_id %s and no email", locked, userID)
	}
	for _, password := range []string{"wrong-password", "right-password"} {
		if line := logRecord(logs, password); line != "" {
			t.Errorf("record = %s, want no %q in it", line, password)
		}
	}
	for _, record := range routeRecords(t, logs, "POST /v1/auth/login") {
		if want := `"password":"[REDACTED]"`; !strings.Contains(record.Request.Body, want) {
			t.Errorf("sign-in: request.body = %s, want %s in it", record.Request.Body, want)
		}
	}
}

// lockedMidway lets three wrong passwords and the right one read an account and compare their passwords while
// a transaction, standing in for the failure that takes the lock in a burst of guesses, holds the account's row
// and locks it. Once that transaction commits, every one of them must answer as a locked account does, so no
// answer tells the right password apart.
func lockedMidway(t *testing.T, f *fixture) {
	const email, password = "heidi@example.com", "right-password"
	userID := f.provision(t, email, password, contract.RoleCustomer)
	attempts := []string{"wrong-password-1", "wrong-password-2", "wrong-password-3", password}
	if conns := f.deps.Pool.Config().MaxConns; conns < int32(len(attempts)) {
		t.Fatalf("the pool holds %d connections, want at least %d, one per waiting sign-in", conns, len(attempts))
	}

	locker, err := f.connect(t).Begin(t.Context())
	if err != nil {
		t.Fatalf("Begin = %v", err)
	}
	defer func() { _ = locker.Rollback(context.Background()) }()
	_, err = locker.Exec(t.Context(), `UPDATE users SET failed_logins = $2, locked_until = $3 WHERE id = $1`,
		userID, f.config.Account.LoginAttempts, time.Now().Add(f.config.Account.Lockout))
	if err != nil {
		t.Fatalf("lock the account = %v", err)
	}

	recorders := make([]*httptest.ResponseRecorder, len(attempts))
	var signingIn sync.WaitGroup
	for i, attempt := range attempts {
		signingIn.Go(func() { recorders[i] = f.do("POST", "/v1/auth/login", credentials(email, attempt), "") })
	}
	waitForLockWaiters(t, f.connect(t), len(attempts))
	if err := locker.Commit(t.Context()); err != nil {
		t.Fatalf("Commit = %v", err)
	}
	signingIn.Wait()

	for i, recorder := range recorders {
		wantProblem(t, recorder, 423, "account_locked", fmt.Sprintf("sign-in %d of %d, the last with the right "+
			"password, read before the lock", i+1, len(attempts)))
	}
}

// connect opens a connection to the fixture's database outside its pool, closed when the test ends.
func (f *fixture) connect(t *testing.T) *pgx.Conn {
	t.Helper()
	connection, err := pgx.Connect(t.Context(), f.deps.Pool.Config().ConnString())
	if err != nil {
		t.Fatalf("connect = %v", err)
	}
	t.Cleanup(func() { _ = connection.Close(context.Background()) })
	return connection
}

// waitForLockWaiters returns once count queries on watcher's database wait for a lock, and fails the test when
// fewer do after ten seconds.
func waitForLockWaiters(t *testing.T, watcher *pgx.Conn, count int) {
	t.Helper()
	var waiting int
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); {
		err := watcher.QueryRow(t.Context(),
			`SELECT count(*) FROM pg_stat_activity
			  WHERE datname = current_database() AND wait_event_type = 'Lock'`).Scan(&waiting)
		if err != nil {
			t.Fatalf("select lock waiters = %v", err)
		}
		if waiting >= count {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("queries waiting for a lock after ten seconds = %d, want %d", waiting, count)
}

// resendCooldown asks for a verification code right after registering, and for a password reset twice in a
// row. A request within ACCOUNT_RESEND_COOLDOWN answers 202 like the others but mails nothing, and the code or
// token mailed before it still works.
func resendCooldown(t *testing.T, f *fixture) {
	const email, password = "ivan@example.com", "correct-horse-4"
	wantStatus(t, f.do("POST", "/v1/auth/register",
		`{"email":"`+email+`","password":"`+password+`","display_name":"Ivan"}`, ""), 201, "register")
	code := codePattern.FindString(f.mailed(t, email, "account.verification"))
	before := len(f.mail.Messages())

	wantStatus(t, f.do("POST", "/v1/auth/verification/resend", `{"email":"`+email+`"}`, ""), 202,
		"resend right after registering")
	wantStatus(t, f.do("POST", "/v1/auth/verification", `{"email":"`+email+`","code":"`+code+`"}`, ""), 204,
		"verify with the code mailed at registration")
	wantStatus(t, f.do("POST", "/v1/auth/password/forgot", `{"email":"`+email+`"}`, ""), 202, "forgot")
	token := tokenPattern.FindString(f.mailed(t, email, "account.password_reset"))
	wantStatus(t, f.do("POST", "/v1/auth/password/forgot", `{"email":"`+email+`"}`, ""), 202,
		"forgot again within the cooldown")

	if after := len(f.mail.Messages()); after != before+1 {
		t.Errorf("messages after a resend and two forgots within the cooldown = %d, want %d, the first reset only",
			after, before+1)
	}
	wantStatus(t, f.do("POST", "/v1/auth/password/reset", `{"token":"`+token+`","password":"new-password-4"}`, ""),
		204, "reset with the first token")
}

// exhaustedCode guesses a verification code wrong six times, which exhausts it, and asks for a new one within
// ACCOUNT_RESEND_COOLDOWN. The resend answers 202 but mails nothing, and the right code stays refused.
func exhaustedCode(t *testing.T, f *fixture) {
	const email, password = "judy@example.com", "correct-horse-5"
	wantStatus(t, f.do("POST", "/v1/auth/register",
		`{"email":"`+email+`","password":"`+password+`","display_name":"Judy"}`, ""), 201, "register")
	code := codePattern.FindString(f.mailed(t, email, "account.verification"))
	wrong := `{"email":"` + email + `","code":"` + otherCode(code) + `"}`
	for attempt := range 5 {
		wantProblem(t, f.do("POST", "/v1/auth/verification", wrong, ""), 422, "invalid_code",
			fmt.Sprintf("wrong code %d", attempt+1))
	}
	wantProblem(t, f.do("POST", "/v1/auth/verification", wrong, ""), 422, "too_many_attempts", "wrong code 6")
	before := len(f.mail.Messages())

	wantStatus(t, f.do("POST", "/v1/auth/verification/resend", `{"email":"`+email+`"}`, ""), 202,
		"resend within the cooldown of the exhausted code")

	if after := len(f.mail.Messages()); after != before {
		t.Errorf("messages after the resend = %d, want %d", after, before)
	}
	wantProblem(t, f.do("POST", "/v1/auth/verification", `{"email":"`+email+`","code":"`+code+`"}`, ""), 422,
		"too_many_attempts", "the right code after the resend")
}

func unknownEmail(t *testing.T, f *fixture) {
	before := len(f.mail.Messages())

	wantStatus(t, f.do("POST", "/v1/auth/password/forgot", `{"email":"nobody@example.com"}`, ""), 202,
		"forgot for an unknown email")
	wantStatus(t, f.do("POST", "/v1/auth/verification/resend", `{"email":"nobody@example.com"}`, ""), 202,
		"resend for an unknown email")

	if after := len(f.mail.Messages()); after != before {
		t.Errorf("messages after requests for an unknown email = %d, want %d", after, before)
	}
}

func platformRoutes(t *testing.T, f *fixture) {
	recorder := f.do("GET", "/ready", "", "")
	wantStatus(t, recorder, 200, "ready")
	if checks, _ := field(t, recorder, "checks").(map[string]any); checks["database"] != "ok" || checks["redis"] != "ok" {
		t.Errorf("ready: checks = %v, want database and redis ok", field(t, recorder, "checks"))
	}

	redisDown := f.deps
	redisDown.Redis = testenv.Redis(t)
	_ = redisDown.Redis.Close()
	recorder = send(newService(t, f.config, redisDown).Handler(), "GET", "/ready", "", nil)
	wantStatus(t, recorder, 503, "ready with Redis down")
	if checks, _ := field(t, recorder, "checks").(map[string]any); checks["redis"] != "unavailable" {
		t.Errorf("ready with Redis down: checks = %v, want redis unavailable", field(t, recorder, "checks"))
	}

	recorder = f.do("GET", "/swagger/index.html", "", "")
	wantStatus(t, recorder, 200, "swagger UI")
	if csp := recorder.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "script-src 'self'") {
		t.Errorf("swagger UI CSP = %q, want scripts allowed from 'self'", csp)
	}
	wantStatus(t, f.do("GET", "/swagger/doc.json", "", ""), 200, "swagger spec")

	const callerTrace = "0af7651916cd43dd8448eb211c80319c"
	f.logs.Reset()
	recorder = send(f.handler, "GET", "/v1/articles", "",
		map[string]string{"traceparent": "00-" + callerTrace + "-b7ad6b7169203331-01"})
	wantStatus(t, recorder, 200, "list in the caller's trace")
	if requestID := recorder.Header().Get("X-Request-ID"); requestID != callerTrace {
		t.Errorf("list in the caller's trace: X-Request-ID = %q, want the trace ID %q", requestID, callerTrace)
	}
	if !strings.Contains(f.logs.String(), `"trace_id":"`+callerTrace+`"`) {
		t.Errorf("list in the caller's trace: logs %s, want the trace ID in the access log", f.logs.String())
	}

	wantProblem(t, f.do("PUT", "/admin/log-level", `{"level":"debug"}`, ""), 401, "unauthenticated",
		"log level without the token")
	wantStatus(t, f.do("PUT", "/admin/log-level", `{"level":"debug"}`, adminToken), 200, "log level with the token")
	if f.level.Level() != slog.LevelDebug {
		t.Errorf("log level with the token: level = %s, want DEBUG", f.level.Level())
	}

	config := f.config
	config.Platform.Admin = platformconfig.Admin{}
	withoutAdmin := newService(t, config, f.deps).Handler()
	wantStatus(t, send(withoutAdmin, "GET", "/admin/log-level", "", nil), 404,
		"log level without an admin token configured")
}

// NewService limits each client address, as httpserver.ClientIP finds it behind the trusted proxies, to
// RATE_LIMIT_PUBLIC requests on the /v1 routes, signed-in or not, and to RATE_LIMIT_LOGIN on the account
// module's public routes, which share one count. A request over a limit answers 429 rate_limited with a
// Retry-After of whole seconds, and another address keeps its own count; the probes are not limited.
func TestNewServiceRateLimit(t *testing.T) {
	type request struct {
		method       string
		target       string
		forwardedFor string
		wantLimited  bool
	}
	tCases := []struct {
		name     string
		public   string
		login    string
		requests []request
	}{
		{
			name:   "the login limit counts the public account routes of an address together, and no other route",
			public: "1000/s",
			login:  "2/min",
			requests: []request{
				{method: "POST", target: "/v1/auth/login", forwardedFor: "203.0.113.1"},
				{method: "POST", target: "/v1/auth/register", forwardedFor: "203.0.113.1"},
				{method: "POST", target: "/v1/auth/password/forgot", forwardedFor: "203.0.113.1", wantLimited: true},
				{method: "POST", target: "/v1/auth/refresh", forwardedFor: "203.0.113.1", wantLimited: true},
				{method: "POST", target: "/v1/auth/login", forwardedFor: "203.0.113.2"},
				{method: "GET", target: "/v1/articles", forwardedFor: "203.0.113.1"},
				{method: "GET", target: "/v1/users/me", forwardedFor: "203.0.113.1"},
			},
		},
		{
			name:   "the public limit counts every /v1 route of an address, and not the probes",
			public: "3/min",
			login:  "1000/s",
			requests: []request{
				{method: "GET", target: "/v1/articles", forwardedFor: "203.0.113.1"},
				{method: "POST", target: "/v1/auth/login", forwardedFor: "203.0.113.1"},
				{method: "GET", target: "/v1/users/me", forwardedFor: "203.0.113.1"},
				{method: "GET", target: "/v1/articles", forwardedFor: "203.0.113.1", wantLimited: true},
				{method: "POST", target: "/v1/auth/login", forwardedFor: "203.0.113.1", wantLimited: true},
				{method: "GET", target: "/v1/users/me", forwardedFor: "203.0.113.1", wantLimited: true},
				{method: "GET", target: "/v1/articles", forwardedFor: "203.0.113.2"},
				{method: "GET", target: "/health", forwardedFor: "203.0.113.1"},
				{method: "GET", target: "/ready", forwardedFor: "203.0.113.1"},
			},
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			f.config.Platform.HTTP.TrustedProxies = []netip.Prefix{netip.MustParsePrefix("192.0.2.0/24")}
			f.config.RateLimit.Public = parseLimit(t, tc.public)
			f.config.RateLimit.Login = parseLimit(t, tc.login)
			handler := newService(t, f.config, f.deps).Handler()

			for n, r := range tc.requests {
				recorder := send(handler, r.method, r.target, "{}", map[string]string{"X-Forwarded-For": r.forwardedFor})

				step := fmt.Sprintf("request %d, %s %s from %s", n+1, r.method, r.target, r.forwardedFor)
				if !r.wantLimited {
					if recorder.Code == http.StatusTooManyRequests {
						t.Errorf("%s: status = 429, want it passed on; body %s", step, recorder.Body)
					}
					continue
				}
				wantProblem(t, recorder, 429, "rate_limited", step)
				if retryAfter, err := strconv.Atoi(recorder.Header().Get("Retry-After")); err != nil || retryAfter < 1 {
					t.Errorf("%s: Retry-After = %q, want whole seconds", step, recorder.Header().Get("Retry-After"))
				}
			}
		})
	}
}

// parseLimit returns text as ratelimit.ParseLimit reads it, and fails t when it is not a limit.
func parseLimit(t *testing.T, text string) ratelimit.Limit {
	t.Helper()
	limit, err := ratelimit.ParseLimit(text)
	if err != nil {
		t.Fatalf("ParseLimit(%q) = %v", text, err)
	}
	return limit
}

// App.Run gives the components the HTTP shutdown timeout and a moment more to stop, so a component that stops on
// that deadline, as the HTTP server does when requests outlive it, reports its own error rather than a timeout.
// A component that does not stop is reported with lifecycle.ErrStopTimeout. Run closes the resources after the
// components.
func TestAppRun(t *testing.T) {
	const shutdown = 300 * time.Millisecond
	errLateStop := errors.New("stopped on the shutdown deadline")
	tCases := []struct {
		name    string
		stop    time.Duration // how long the component takes to return once its context ends
		never   bool          // the component does not return
		result  error         // what the component returns
		wantErr error         // nil means Run returns nil
		notErr  error         // an error Run must not report
	}{
		{name: "a component that stops in time gives nil"},
		{
			name:    "a component that stops on the shutdown deadline reports its own error, not a timeout",
			stop:    shutdown + 50*time.Millisecond,
			result:  errLateStop,
			wantErr: errLateStop,
			notErr:  lifecycle.ErrStopTimeout,
		},
		{
			name:    "a component that does not stop is reported as late",
			never:   true,
			wantErr: lifecycle.ErrStopTimeout,
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			config, err := app.LoadConfig(env(map[string]string{
				"DATABASE_URL":             testenv.Postgres(t, nil).Config().ConnString(),
				"REDIS_URL":                redisURL(testenv.Redis(t)),
				"HTTP_SHUTDOWN_TIMEOUT":    shutdown.String(),
				"ACCOUNT_JWT_SECRET":       jwtSecret,
				"ACCOUNT_BCRYPT_COST":      "10",
				"PAYMENT_PROVIDER_API_KEY": providerKey,
				"PAYMENT_WEBHOOK_SECRET":   webhookSecret,
			}))
			if err != nil {
				t.Fatalf("LoadConfig = %v", err)
			}
			application, err := app.New(t.Context(), config)
			if err != nil {
				t.Fatalf("New = %v", err)
			}
			release := make(chan struct{})
			t.Cleanup(func() { close(release) })
			component := lifecycle.ComponentFunc(func(ctx context.Context) error {
				<-ctx.Done()
				if tc.never {
					<-release
				}
				time.Sleep(tc.stop)
				return tc.result
			})
			ctx, cancel := context.WithCancel(t.Context())
			cancel()

			err = application.Run(ctx, component)

			if !errors.Is(err, tc.wantErr) || (tc.wantErr == nil && err != nil) {
				t.Errorf("Run = %v, want %v", err, tc.wantErr)
			}
			if tc.notErr != nil && errors.Is(err, tc.notErr) {
				t.Errorf("Run = %v, want no %v", err, tc.notErr)
			}
		})
	}
}
