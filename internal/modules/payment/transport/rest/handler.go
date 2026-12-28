package rest

import (
	"log/slog"
	"net/http"

	"github.com/google/uuid"

	accountcontract "github.com/snykk/go-rest-boilerplate/internal/modules/account/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/auth"
	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
)

// Handler serves the payment endpoints and the provider's webhooks.
type Handler struct {
	useCases UseCases
	verifier *Verifier
	log      *slog.Logger
}

// NewHandler returns a Handler over useCases that takes the webhooks verifier accepts. It records an unexpected error
// with httpserver.RecordError, in the request's access record or, without one, through log.
func NewHandler(useCases UseCases, verifier *Verifier, log *slog.Logger) *Handler {
	return &Handler{useCases: useCases, verifier: verifier, log: log}
}

// caller returns the signed-in account a request comes from, as staff when its token carries the role. It answers 401
// unauthenticated, and returns false, for a request with no caller, as on a route mounted without authentication.
func caller(w http.ResponseWriter, r *http.Request) (usecase.Caller, bool) {
	principal, ok := auth.PrincipalFrom(r.Context())
	if !ok {
		w.Header().Set("WWW-Authenticate", "Bearer")
		httpserver.WriteProblem(w, r, httpserver.Problem{
			Status: http.StatusUnauthorized,
			Code:   "unauthenticated",
			Detail: "the request needs valid credentials",
		})
		return usecase.Caller{}, false
	}
	return usecase.Caller{AccountID: principal.ID, Staff: principal.HasRole(accountcontract.RoleStaff)}, true
}

// orderID returns the order ID of the path in canonical form. It answers 404 not_found, and returns false, for one that
// is not a UUID, since no order can have it.
func (h *Handler) orderID(w http.ResponseWriter, r *http.Request) (string, bool) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		h.fail(w, r, domain.ErrOrderNotFound)
		return "", false
	}
	return id.String(), true
}
