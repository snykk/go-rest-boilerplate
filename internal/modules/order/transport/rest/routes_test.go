package rest_test

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/transport/rest"
	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
)

// Routes puts each endpoint on the group it belongs to, whose middleware sees each request first.
func TestHandlerRoutes(t *testing.T) {
	named := func(name string) httpserver.Middleware {
		return func(http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.Header().Set("Group", name) })
		}
	}
	router := httpserver.NewRouter()
	handler := rest.NewHandler(NewMockUseCases(gomock.NewController(t)), slog.New(slog.NewTextHandler(io.Discard, nil)))
	handler.Routes(router.Group("/v1", named("orders")), router.Group("/v1", named("staff")),
		router.Group("/v1", named("preview")), router.Group("/v1", named("checkout")))
	served := router.Handler()

	for _, route := range []struct {
		method string
		target string
		want   string
	}{
		{method: http.MethodGet, target: "/v1/orders", want: "orders"},
		{method: http.MethodGet, target: "/v1/orders/" + orderID, want: "orders"},
		{method: http.MethodPost, target: "/v1/orders/" + orderID + "/cancel", want: "orders"},
		{method: http.MethodPost, target: "/v1/orders/" + orderID + "/ship", want: "staff"},
		{method: http.MethodPost, target: "/v1/orders/" + orderID + "/deliver", want: "staff"},
		{method: http.MethodPost, target: "/v1/checkout/preview", want: "preview"},
		{method: http.MethodPost, target: "/v1/checkout", want: "checkout"},
	} {
		recorder := httptest.NewRecorder()
		served.ServeHTTP(recorder, httptest.NewRequest(route.method, route.target, nil))

		if got := recorder.Header().Get("Group"); got != route.want {
			t.Errorf("%s %s = group %q, want %q", route.method, route.target, got, route.want)
		}
	}
}
