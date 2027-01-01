package rest

import (
	"errors"
	"net/http"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/domain"
	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
	"github.com/snykk/go-rest-boilerplate/internal/platform/validate"
)

// fields are the request fields whose value each domain error refuses.
var fields = []struct {
	err   error
	field string
}{
	{err: domain.ErrAddressNotFound, field: "address_id"},
	{err: domain.ErrVoucherNotFound, field: "voucher_code"},
	{err: domain.ErrVoucherNotApplicable, field: "voucher_code"},
	{err: domain.ErrInvalidTracking, field: "tracking"},
}

// conflicts are the problem codes of the domain errors that answer 409.
var conflicts = []struct {
	err  error
	code string
}{
	{err: domain.ErrCartEmpty, code: "cart_empty"},
	{err: domain.ErrVoucherExhausted, code: "voucher_exhausted"},
	{err: domain.ErrVoucherAlreadyUsed, code: "voucher_already_used"},
	{err: domain.ErrInvalidTransition, code: "invalid_transition"},
}

// fail answers err with the problem of the domain error it is: 404 not_found, 422 validation_failed naming a field, or
// 409 with a code of its own, product_unavailable and out_of_stock naming the products. Any other error is answered 500
// internal, and its cause is logged, never returned.
func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	if problem, ok := problemOf(err); ok {
		httpserver.WriteProblem(w, r, problem)
		return
	}

	httpserver.RecordError(r, h.log, err)
	httpserver.WriteProblem(w, r, httpserver.Problem{
		Status: http.StatusInternalServerError,
		Code:   "internal",
		Detail: "internal server error",
	})
}

func problemOf(err error) (httpserver.Problem, bool) {
	if errors.Is(err, domain.ErrOrderNotFound) {
		return httpserver.Problem{
			Status: http.StatusNotFound,
			Code:   "not_found",
			Detail: domain.ErrOrderNotFound.Error(),
		}, true
	}
	for _, refused := range fields {
		if errors.Is(err, refused.err) {
			return httpserver.ValidationProblem(validate.Errors{{
				Field:   refused.field,
				Rule:    refused.field,
				Message: refused.err.Error(),
			}}), true
		}
	}
	for _, conflict := range conflicts {
		if errors.Is(err, conflict.err) {
			return conflictProblem(conflict.code, conflict.err), true
		}
	}
	if unavailable, ok := errors.AsType[*domain.ProductUnavailableError](err); ok {
		return conflictProblem("product_unavailable", unavailable), true
	}
	if short, ok := errors.AsType[*domain.OutOfStockError](err); ok {
		return conflictProblem("out_of_stock", short), true
	}
	return httpserver.Problem{}, false
}

func conflictProblem(code string, err error) httpserver.Problem {
	return httpserver.Problem{Status: http.StatusConflict, Code: code, Detail: err.Error()}
}
