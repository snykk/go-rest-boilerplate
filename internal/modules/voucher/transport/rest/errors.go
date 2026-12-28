package rest

import (
	"errors"
	"net/http"

	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/domain"
	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
	"github.com/snykk/go-rest-boilerplate/internal/platform/validate"
)

// fields are the request fields whose value each domain error refuses.
var fields = []struct {
	err   error
	field string
}{
	{err: domain.ErrInvalidCode, field: "code"},
	{err: domain.ErrInvalidKind, field: "kind"},
	{err: domain.ErrInvalidValue, field: "value"},
	{err: domain.ErrInvalidMinSubtotal, field: "min_subtotal"},
	{err: domain.ErrInvalidMaxDiscount, field: "max_discount"},
	{err: domain.ErrInvalidWindow, field: "valid_until"},
	{err: domain.ErrInvalidQuota, field: "quota"},
	{err: domain.ErrInvalidPerAccount, field: "per_account"},
}

// fail answers err with the problem of the domain error it is: 422 validation_failed naming the field of a refused
// term, and 409 voucher_code_taken. Any other error is answered 500 internal, and its cause is logged, never returned.
func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	for _, refused := range fields {
		if errors.Is(err, refused.err) {
			httpserver.WriteProblem(w, r, httpserver.ValidationProblem(validate.Errors{{
				Field:   refused.field,
				Rule:    refused.field,
				Message: refused.err.Error(),
			}}))
			return
		}
	}
	if errors.Is(err, domain.ErrCodeTaken) {
		httpserver.WriteProblem(w, r, httpserver.Problem{
			Status: http.StatusConflict,
			Code:   "voucher_code_taken",
			Detail: domain.ErrCodeTaken.Error(),
		})
		return
	}

	httpserver.RecordError(r, h.log, err)
	httpserver.WriteProblem(w, r, httpserver.Problem{
		Status: http.StatusInternalServerError,
		Code:   "internal",
		Detail: "internal server error",
	})
}
