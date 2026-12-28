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

	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/transport/rest"
	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
)

const (
	productID  = "0193f0a2-6c1e-7b3d-9a52-3f0f6a1d2c46"
	categoryID = "0193f0a2-6c1e-7b3d-9a52-3f0f6a1d2c47"
	parentID   = "0193f0a2-6c1e-7b3d-9a52-3f0f6a1d2c48"
	// productBody is the mug as a request sends it.
	productBody = `{"sku":"MUG-01","name":"Mug","description":"Holds tea.","category_id":"` + categoryID +
		`","price":1250}`
	// productJSON is viewFixture as the API returns it.
	productJSON = `{"id":"` + productID + `","sku":"MUG-01","name":"Mug","description":"Holds tea.",
		"category_id":"` + categoryID + `","price":1250,"currency":"USD","active":true,
		"created_at":"2026-12-28T09:00:00Z","updated_at":"2026-12-28T09:00:00Z"}`
	// categoryBody is the category of the mugs as a request sends it.
	categoryBody = `{"name":"Mugs","parent_id":"` + parentID + `"}`
	// categoryJSON is categoryFixture as the API returns it.
	categoryJSON = `{"id":"` + categoryID + `","name":"Mugs","parent_id":"` + parentID + `"}`
)

// errStoreDown is a store failing on its own; its cause, the address, must never reach a response.
var errStoreDown = errors.New("dial tcp 10.0.0.1:5432: connection refused")

// inputFixture is productBody as the use cases receive it.
func inputFixture() usecase.ProductInput {
	return usecase.ProductInput{
		SKU:         "MUG-01",
		Name:        "Mug",
		Description: "Holds tea.",
		CategoryID:  categoryID,
		Price:       1250,
	}
}

// viewFixture is the mug as the use cases return it.
func viewFixture() usecase.ProductView {
	createdAt := time.Date(2026, 12, 28, 9, 0, 0, 0, time.UTC)
	return usecase.ProductView{
		ID:          productID,
		SKU:         "MUG-01",
		Name:        "Mug",
		Description: "Holds tea.",
		CategoryID:  categoryID,
		Price:       1250,
		Currency:    "USD",
		Active:      true,
		CreatedAt:   createdAt,
		UpdatedAt:   createdAt,
	}
}

// categoryFixture is the category of the mugs, under parentID, as the use cases return it.
func categoryFixture() usecase.CategoryView {
	return usecase.CategoryView{ID: categoryID, Name: "Mugs", ParentID: parentID}
}

// fixture is a Handler over mocked use cases, with its reads and changes on the /v1 group of a router of its own.
// The handler logs into logs.
type fixture struct {
	products   *MockProductUseCases
	categories *MockCategoryUseCases
	logs       *bytes.Buffer
	handler    http.Handler
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	controller := gomock.NewController(t)
	f := &fixture{
		products:   NewMockProductUseCases(controller),
		categories: NewMockCategoryUseCases(controller),
		logs:       &bytes.Buffer{},
	}
	router := httpserver.NewRouter()
	v1 := router.Group("/v1")
	rest.NewHandler(f.products, f.categories, slog.New(slog.NewJSONHandler(f.logs, nil))).Routes(v1, v1)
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
