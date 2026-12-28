package rest_test

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/transport/rest"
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

// Routes puts the read on the read group and the count on the write group.
func TestHandlerRoutes(t *testing.T) {
	tCases := []struct {
		name   string
		method string
		want   string
	}{
		{name: "getting the stock is a read", method: http.MethodGet, want: "read"},
		{name: "setting the stock is a change", method: http.MethodPut, want: "write"},
	}

	router := httpserver.NewRouter()
	handler := rest.NewHandler(NewMockUseCases(gomock.NewController(t)), slog.New(slog.NewTextHandler(io.Discard, nil)))
	handler.Routes(router.Group("/v1", answerAs("read")), router.Group("/v1", answerAs("write")))
	served := router.Handler()

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			served.ServeHTTP(recorder, httptest.NewRequest(tc.method, target, nil))

			if got := recorder.Header().Get("Group"); got != tc.want {
				t.Errorf("%s %s went to group %q (status %d), want %q", tc.method, target, got, recorder.Code, tc.want)
			}
		})
	}
}
