package rest

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/google/uuid"

	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
	"github.com/snykk/go-rest-boilerplate/internal/platform/validate"
)

// Handler serves the catalog endpoints.
type Handler struct {
	products   ProductUseCases
	categories CategoryUseCases
	log        *slog.Logger
}

// NewHandler returns a Handler over products and categories. It records an unexpected error with
// httpserver.RecordError, in the request's access record or, without one, through log.
func NewHandler(products ProductUseCases, categories CategoryUseCases, log *slog.Logger) *Handler {
	return &Handler{products: products, categories: categories, log: log}
}

// decode reads the request body into body, a pointer to a request type, and checks its validate tags. When the body
// is malformed or invalid, it answers with the problem and returns false.
func (h *Handler) decode(w http.ResponseWriter, r *http.Request, body any) bool {
	if problem := httpserver.DecodeJSON(r, body); problem != nil {
		httpserver.WriteProblem(w, r, *problem)
		return false
	}

	err := validate.Struct(body)
	if err == nil {
		return true
	}
	if fields, ok := errors.AsType[validate.Errors](err); ok {
		httpserver.WriteProblem(w, r, httpserver.ValidationProblem(fields))
		return false
	}
	h.fail(w, r, err)
	return false
}

// pathID returns the {id} of the path in canonical form. It answers 404 not_found, and returns false, for one that is
// not a UUID, since no product or category can have it.
func pathID(w http.ResponseWriter, r *http.Request) (string, bool) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		httpserver.WriteProblem(w, r, httpserver.Problem{
			Status: http.StatusNotFound,
			Code:   "not_found",
			Detail: "nothing has this ID",
		})
		return "", false
	}
	return id.String(), true
}
