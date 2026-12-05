package rest

import (
	"log/slog"
	"net/http"

	"github.com/google/uuid"

	"github.com/snykk/go-rest-boilerplate/internal/platform/auth"
)

// Handler serves the comment endpoints.
type Handler struct {
	useCases UseCases
	log      *slog.Logger
}

// NewHandler returns a Handler over useCases. It records an unexpected error with httpserver.RecordError, in the
// request's access record or, without one, through log.
func NewHandler(useCases UseCases, log *slog.Logger) *Handler {
	return &Handler{useCases: useCases, log: log}
}

// caller returns the signed-in user a request comes from. It answers 401 unauthenticated, and returns false,
// for a request with no caller, as on a route mounted without authentication.
func caller(w http.ResponseWriter, r *http.Request) (auth.Principal, bool) {
	principal, ok := auth.PrincipalFrom(r.Context())
	if !ok {
		unauthenticated(w, r)
		return auth.Principal{}, false
	}
	return principal, true
}

// invalidIDMessage is the reason a problem gives for an ID that parseID refuses.
const invalidIDMessage = "must be a UUID written as 36 hexadecimal digits and hyphens"

// parseID returns s in lower case when it is a UUID written as 36 hexadecimal digits and hyphens
// (xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx), in either case, and false for any other spelling, such as one in braces,
// a URN or 32 digits without hyphens.
func parseID(s string) (string, bool) {
	if len(s) != 36 {
		return "", false
	}
	id, err := uuid.Parse(s)
	if err != nil {
		return "", false
	}
	return id.String(), true
}
