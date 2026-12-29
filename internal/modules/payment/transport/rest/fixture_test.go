package rest_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/transport/rest"
	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/auth"
	"github.com/snykk/go-rest-boilerplate/internal/platform/config"
	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
)

const (
	accountID = "0193f0a2-6c1e-7b3d-9a52-3f0f6a1d2c44"
	orderID   = "0193f0a2-6c1e-7b3d-9a52-3f0f6a1d2c50"
	paymentID = "0193f0a2-6c1e-7b3d-9a52-3f0f6a1d2c60"

	// processingJSON and failedJSON are processingView and failedView as responses.
	processingJSON = `{"id":"` + paymentID + `","order_id":"` + orderID + `","state":"processing","amount":2250,` +
		`"currency":"USD","intent_id":"pi_1","confirm_url":"http://pay.test/pi_1","created_at":"2026-12-28T09:00:00Z"}`
	failedJSON = `{"id":"` + paymentID + `","order_id":"` + orderID + `","state":"failed","amount":2250,` +
		`"currency":"USD","intent_id":"pi_1","confirm_url":"http://pay.test/pi_1","failure_reason":"card_declined",` +
		`"created_at":"2026-12-28T09:00:00Z"}`

	webhookSecret = "webhook-secret"
	tolerance     = 5 * time.Minute
)

var baseTime = time.Date(2026, 12, 28, 9, 0, 0, 0, time.UTC)

// fixedClock is always at baseTime.
type fixedClock struct{}

func (fixedClock) Now() time.Time { return baseTime }

// customer and staff are the callers of the requests to /v1 and to /staff.
var (
	customer = usecase.Caller{AccountID: accountID}
	staff    = usecase.Caller{AccountID: accountID, Staff: true}
)

// errStoreDown is a store failing on its own; its cause, the address, must never reach a response.
var errStoreDown = errors.New("dial tcp 10.0.0.1:5432: connection refused")

// processingView is a payment that waits for the buyer, as the use cases return it.
func processingView() usecase.PaymentView {
	return usecase.PaymentView{
		ID:         paymentID,
		OrderID:    orderID,
		State:      domain.StateProcessing,
		Amount:     2250,
		Currency:   "USD",
		IntentID:   "pi_1",
		ConfirmURL: "http://pay.test/pi_1",
		CreatedAt:  baseTime,
	}
}

// failedView is processingView after the bank declined it.
func failedView() usecase.PaymentView {
	view := processingView()
	view.State, view.FailureReason = domain.StateFailed, "card_declined"
	return view
}

// fixture is a Handler over mocked use cases. The requests of its /v1 group come from accountID as a customer, and
// those of its /staff group from the same account as staff, as auth.Authenticate passes them on. On /open it is mounted
// with no caller, as on a group without authentication. The handler logs into logs.
type fixture struct {
	useCases *MockUseCases
	logs     *bytes.Buffer
	handler  http.Handler
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{useCases: NewMockUseCases(gomock.NewController(t)), logs: &bytes.Buffer{}}
	router := httpserver.NewRouter()
	verifier := rest.NewVerifier(config.NewSecret(webhookSecret), tolerance, fixedClock{})
	handler := rest.NewHandler(f.useCases, verifier, slog.New(slog.NewJSONHandler(f.logs, nil)))
	for _, group := range []*httpserver.Router{
		router.Group("/v1", signedIn("customer")),
		router.Group("/staff", signedIn("staff")),
		router.Group("/open"),
	} {
		handler.Routes(group, group, group)
	}
	f.handler = router.Handler()
	return f
}

// signedIn is middleware that passes every request on with accountID as its caller, in role.
func signedIn(role string) httpserver.Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			principal := auth.Principal{ID: accountID, Roles: []string{role}}
			next.ServeHTTP(w, r.WithContext(auth.WithPrincipal(r.Context(), principal)))
		})
	}
}

// outcome is what a case expects of a response.
type outcome struct {
	status int
	code   string // the problem code; "" on success
	field  string // the one field a validation_failed problem names; "" when none is checked
	body   string // the JSON body on success; "" means no body
	logged string // text the log must hold; "" means none is checked
}

// exchange is one request and the response it must get, over mocks that mock sets up; a nil mock expects no call.
type exchange struct {
	name   string
	target string
	body   string
	mock   func(f *fixture)
	want   outcome
}

// checkExchanges sends each exchange's request with method, to a fixture of its own, and checks the response. It
// fails when a response repeats the cause of an unexpected error.
func checkExchanges(t *testing.T, method string, tCases []exchange) {
	t.Helper()
	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			if tc.mock != nil {
				tc.mock(f)
			}
			recorder := httptest.NewRecorder()

			f.handler.ServeHTTP(recorder, httptest.NewRequest(method, tc.target, strings.NewReader(tc.body)))

			f.check(t, recorder, tc.want)
		})
	}
}

func (f *fixture) check(t *testing.T, recorder *httptest.ResponseRecorder, want outcome) {
	t.Helper()
	if recorder.Code != want.status {
		t.Fatalf("status = %d, want %d; body %s", recorder.Code, want.status, recorder.Body)
	}
	if strings.Contains(recorder.Body.String(), "10.0.0.1") {
		t.Errorf("body = %s, want the cause kept out", recorder.Body)
	}
	if !strings.Contains(f.logs.String(), want.logged) {
		t.Errorf("logs = %s, want %q logged", f.logs, want.logged)
	}

	switch {
	case want.code != "":
		checkProblem(t, recorder, want)
	case want.body == "":
		if recorder.Body.Len() != 0 {
			t.Errorf("body = %s, want none", recorder.Body)
		}
	case !sameJSON(t, recorder.Body.String(), want.body):
		t.Errorf("body = %s, want %s", recorder.Body, want.body)
	}
}

// checkProblem compares the problem recorder carries with the code and the field want names.
func checkProblem(t *testing.T, recorder *httptest.ResponseRecorder, want outcome) {
	t.Helper()
	var problem httpserver.Problem
	if err := json.Unmarshal(recorder.Body.Bytes(), &problem); err != nil {
		t.Fatalf("body %s is not a problem: %v", recorder.Body, err)
	}
	if problem.Code != want.code {
		t.Errorf("problem code = %q, want %q", problem.Code, want.code)
	}
	if want.field != "" && (len(problem.Errors) != 1 || problem.Errors[0].Field != want.field) {
		t.Errorf("problem errors = %+v, want one naming %q", problem.Errors, want.field)
	}
}

// sameJSON reports whether two JSON documents hold the same values.
func sameJSON(t *testing.T, got, want string) bool {
	t.Helper()
	var gotValue, wantValue any
	if err := json.Unmarshal([]byte(got), &gotValue); err != nil {
		t.Fatalf("got %s is not JSON: %v", got, err)
	}
	if err := json.Unmarshal([]byte(want), &wantValue); err != nil {
		t.Fatalf("want %s is not JSON: %v", want, err)
	}
	return reflect.DeepEqual(gotValue, wantValue)
}
