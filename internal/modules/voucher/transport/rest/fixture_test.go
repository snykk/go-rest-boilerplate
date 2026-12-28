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

	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/transport/rest"
	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
)

const (
	target = "/v1/vouchers"

	// voucherBody asks for the voucher of viewFixture, with its code in lower case and one use per account by default.
	voucherBody = `{"code":"welcome10","kind":"percent","value":10,"min_subtotal":5000,"max_discount":2000,` +
		`"valid_from":"2026-12-28T09:00:00Z","valid_until":"2026-12-29T09:00:00Z","quota":100}`
	// voucherJSON is viewFixture as a response.
	voucherJSON = `{"id":"voucher-1","code":"WELCOME10","kind":"percent","value":10,"min_subtotal":5000,` +
		`"max_discount":2000,"valid_from":"2026-12-28T09:00:00Z","valid_until":"2026-12-29T09:00:00Z","quota":100,` +
		`"per_account":1,"held":3,"redeemed":40,"created_at":"2026-12-28T09:00:00Z"}`
)

var baseTime = time.Date(2026, 12, 28, 9, 0, 0, 0, time.UTC)

// errStoreDown is a store failing on its own; its cause, the address, must never reach a response.
var errStoreDown = errors.New("dial tcp 10.0.0.1:5432: connection refused")

// viewFixture is a voucher of 10% off, up to 2000, for a day from baseTime, as the use cases return it.
func viewFixture() usecase.VoucherView {
	return usecase.VoucherView{
		ID:          "voucher-1",
		Code:        "WELCOME10",
		Kind:        domain.KindPercent,
		Value:       10,
		MinSubtotal: 5000,
		MaxDiscount: 2000,
		ValidFrom:   baseTime,
		ValidUntil:  baseTime.Add(24 * time.Hour),
		Quota:       100,
		PerAccount:  1,
		Held:        3,
		Redeemed:    40,
		CreatedAt:   baseTime,
	}
}

// fixture is a Handler over mocked use cases, on the /v1 group of a router of its own. The handler logs into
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
	rest.NewHandler(f.useCases, slog.New(slog.NewJSONHandler(f.logs, nil))).Routes(router.Group("/v1"))
	f.handler = router.Handler()
	return f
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
