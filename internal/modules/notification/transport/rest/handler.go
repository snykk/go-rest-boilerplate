package rest

import (
	"log/slog"
	"net/http"

	"github.com/google/uuid"

	"github.com/snykk/go-rest-boilerplate/internal/modules/notification/domain"
	"github.com/snykk/go-rest-boilerplate/internal/platform/auth"
	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
)

// Handler serves the endpoints of stock alerts.
type Handler struct {
	useCases UseCases
	log      *slog.Logger
}

// NewHandler returns a Handler over useCases. It records an unexpected error with httpserver.RecordError, in the
// request's access record or, without one, through log.
func NewHandler(useCases UseCases, log *slog.Logger) *Handler {
	return &Handler{useCases: useCases, log: log}
}

// target returns the ID of the signed-in account a request comes from and that of the product in its path, in canonical
// form. It answers the request and returns false when one is missing: 401 unauthenticated for a request with no caller,
// as on a route mounted without authentication, and 404 not_found for an ID that is not a UUID, since no product can
// have it.
func (h *Handler) target(w http.ResponseWriter, r *http.Request) (accountID, productID string, ok bool) {
	principal, ok := auth.PrincipalFrom(r.Context())
	if !ok {
		w.Header().Set("WWW-Authenticate", "Bearer")
		httpserver.WriteProblem(w, r, httpserver.Problem{
			Status: http.StatusUnauthorized,
			Code:   "unauthenticated",
			Detail: "the request needs valid credentials",
		})
		return "", "", false
	}
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		h.fail(w, r, domain.ErrProductNotFound)
		return "", "", false
	}
	return principal.ID, id.String(), true
}
