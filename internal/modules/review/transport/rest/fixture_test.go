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

	"github.com/snykk/go-rest-boilerplate/internal/modules/review/transport/rest"
	"github.com/snykk/go-rest-boilerplate/internal/modules/review/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/auth"
	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
)

const (
	accountID = "0193f0a2-6c1e-7b3d-9a52-3f0f6a1d2c44"
	productID = "0193f0a2-6c1e-7b3d-9a52-3f0f6a1d2c46"
	// target is where the product's reviews are for a signed-in caller, and openTarget the same without one.
	target     = "/v1/products/" + productID + "/reviews"
	openTarget = "/open/products/" + productID + "/reviews"

	// reviewJSON is viewFixture as a response.
	reviewJSON = `{"id":"review-1","product_id":"` + productID + `","author":"Ada Lovelace","rating":5,` +
		`"body":"Holds tea.","created_at":"2027-01-01T09:00:00Z"}`
)

// errStoreDown is a store failing on its own; its cause, the address, must never reach a response.
var errStoreDown = errors.New("dial tcp 10.0.0.1:5432: connection refused")

// viewFixture is ada's review of the product, as the use cases return it.
func viewFixture() usecase.ReviewView {
	return usecase.ReviewView{
		ID:        "review-1",
		ProductID: productID,
		Author:    "Ada Lovelace",
		Rating:    5,
		Body:      "Holds tea.",
		CreatedAt: time.Date(2027, 1, 1, 9, 0, 0, 0, time.UTC),
	}
}

// fixture is a Handler over mocked use cases. The requests of its /v1 group come from accountID, as auth.Authenticate
// passes them on. On /open it is mounted with no caller, as on a group without authentication. The handler logs into
// logs.
type fixture struct {
	useCases *MockUseCases
	logs     *bytes.Buffer
	handler  http.Handler
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{useCases: NewMockUseCases(gomock.NewController(t)), logs: &bytes.Buffer{}}
	router := httpserver.NewRouter()
	handler := rest.NewHandler(f.useCases, slog.New(slog.NewJSONHandler(f.logs, nil)))
	for _, group := range []*httpserver.Router{router.Group("/v1", signedIn), router.Group("/open")} {
		handler.Routes(group, group)
	}
	f.handler = router.Handler()
	return f
}

// signedIn is middleware that passes every request on with accountID as its caller.
func signedIn(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r.WithContext(auth.WithPrincipal(r.Context(), auth.Principal{ID: accountID})))
	})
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
