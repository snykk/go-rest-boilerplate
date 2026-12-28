package rest

import (
	"errors"
	"net/http"

	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/domain"
	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
	"github.com/snykk/go-rest-boilerplate/internal/platform/validate"
)

// problems is how the API answers each domain error: with status and code, or, when field is set, with a
// validation_failed problem that names the request field holding the refused value and the rule it breaks.
var problems = []struct {
	err    error
	status int
	code   string
	field  string
	rule   string
}{
	{err: domain.ErrProductNotFound, status: http.StatusNotFound, code: "not_found"},
	{err: domain.ErrSKUTaken, status: http.StatusConflict, code: "sku_taken"},
	{err: domain.ErrInvalidSKU, field: "sku", rule: "sku"},
	{err: domain.ErrInvalidName, field: "name", rule: "name"},
	{err: domain.ErrInvalidDescription, field: "description", rule: "description"},
	{err: domain.ErrInvalidPrice, field: "price", rule: "price"},
	{err: domain.ErrUnknownCategory, field: "category_id", rule: "category"},
	{err: domain.ErrCategoryNotFound, status: http.StatusNotFound, code: "not_found"},
	{err: domain.ErrCategoryNameTaken, status: http.StatusConflict, code: "category_name_taken"},
	{err: domain.ErrInvalidCategoryName, field: "name", rule: "name"},
	{err: domain.ErrInvalidParent, field: "parent_id", rule: "parent"},
	{err: domain.ErrCategoryNotEmpty, status: http.StatusConflict, code: "category_not_empty"},
}

// fail answers err with the problem of the domain error it is. Any other error is answered 500 internal, and its
// cause is logged, never returned.
func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	for _, problem := range problems {
		if !errors.Is(err, problem.err) {
			continue
		}
		answer := httpserver.Problem{Status: problem.status, Code: problem.code, Detail: problem.err.Error()}
		if problem.field != "" {
			answer = httpserver.ValidationProblem(validate.Errors{{
				Field:   problem.field,
				Rule:    problem.rule,
				Message: problem.err.Error(),
			}})
		}
		httpserver.WriteProblem(w, r, answer)
		return
	}

	httpserver.RecordError(r, h.log, err)
	httpserver.WriteProblem(w, r, httpserver.Problem{
		Status: http.StatusInternalServerError,
		Code:   "internal",
		Detail: "internal server error",
	})
}
