package rest_test

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/transport/rest"
	"github.com/snykk/go-rest-boilerplate/internal/platform/config"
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
	verifier := rest.NewVerifier(config.NewSecret(webhookSecret), tolerance, fixedClock{})
	handler := rest.NewHandler(NewMockUseCases(gomock.NewController(t)), verifier, slog.New(slog.DiscardHandler))
	handler.Routes(router.Group("/v1", named("orders")), router.Group("/v1", named("pay")),
		router.Group("/v1", named("webhook")))
	served := router.Handler()

	for _, route := range []struct {
		method string
		target string
		want   string
	}{
		{method: http.MethodGet, target: paymentTarget, want: "orders"},
		{method: http.MethodPost, target: paymentTarget, want: "pay"},
		{method: http.MethodPost, target: "/v1/payments/webhook", want: "webhook"},
	} {
		recorder := httptest.NewRecorder()
		served.ServeHTTP(recorder, httptest.NewRequest(route.method, route.target, nil))

		if got := recorder.Header().Get("Group"); got != route.want {
			t.Errorf("%s %s = group %q, want %q", route.method, route.target, got, route.want)
		}
	}
}
