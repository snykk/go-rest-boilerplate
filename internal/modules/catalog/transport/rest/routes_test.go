package rest_test

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/transport/rest"
	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
)

// answerAs is a middleware that answers every request itself, naming group in the Group header.
func answerAs(group string) httpserver.Middleware {
	return func(http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Group", group)
			w.WriteHeader(http.StatusNoContent)
		})
	}
}

// Routes puts the reads on the read group and every change on the write group.
func TestHandlerRoutes(t *testing.T) {
	const product, category = "/v1/products/" + productID, "/v1/categories/" + categoryID
	tCases := []struct {
		name   string
		method string
		target string
		want   string
	}{
		{name: "listing products is a read", method: http.MethodGet, target: "/v1/products", want: "read"},
		{name: "getting a product is a read", method: http.MethodGet, target: product, want: "read"},
		{name: "listing categories is a read", method: http.MethodGet, target: "/v1/categories", want: "read"},
		{name: "creating a product is a change", method: http.MethodPost, target: "/v1/products", want: "write"},
		{name: "replacing a product is a change", method: http.MethodPut, target: product, want: "write"},
		{name: "deactivating a product is a change", method: http.MethodDelete, target: product, want: "write"},
		{name: "creating a category is a change", method: http.MethodPost, target: "/v1/categories", want: "write"},
		{name: "replacing a category is a change", method: http.MethodPut, target: category, want: "write"},
		{name: "deleting a category is a change", method: http.MethodDelete, target: category, want: "write"},
	}

	router := httpserver.NewRouter()
	controller := gomock.NewController(t)
	handler := rest.NewHandler(NewMockProductUseCases(controller), NewMockCategoryUseCases(controller),
		slog.New(slog.NewTextHandler(io.Discard, nil)))
	handler.Routes(router.Group("/v1", answerAs("read")), router.Group("/v1", answerAs("write")))
	served := router.Handler()

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			served.ServeHTTP(recorder, httptest.NewRequest(tc.method, tc.target, nil))

			if got := recorder.Header().Get("Group"); got != tc.want {
				t.Errorf("%s %s went to group %q (status %d), want %q", tc.method, tc.target, got, recorder.Code, tc.want)
			}
		})
	}
}
