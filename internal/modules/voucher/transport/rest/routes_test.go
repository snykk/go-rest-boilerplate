package rest_test

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/transport/rest"
	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
)

// Routes puts both endpoints on the staff group, whose middleware sees each request first.
func TestHandlerRoutes(t *testing.T) {
	refuse := func(http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) })
	}
	router := httpserver.NewRouter()
	handler := rest.NewHandler(NewMockUseCases(gomock.NewController(t)), slog.New(slog.NewTextHandler(io.Discard, nil)))
	handler.Routes(router.Group("/v1", refuse))
	served := router.Handler()

	for _, method := range []string{http.MethodPost, http.MethodGet} {
		recorder := httptest.NewRecorder()
		served.ServeHTTP(recorder, httptest.NewRequest(method, target, nil))

		if recorder.Code != http.StatusTeapot {
			t.Errorf("%s %s = %d, want %d from the group's middleware", method, target, recorder.Code, http.StatusTeapot)
		}
	}
}
