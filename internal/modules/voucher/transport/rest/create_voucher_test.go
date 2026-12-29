package rest_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/usecase"
)

// POST /vouchers stores a voucher, for one use per account unless the body says otherwise. A refused term is 422 naming
// its field, and a code in use is a conflict.
func TestHandlerCreateVoucher(t *testing.T) {
	terms := domain.Terms{
		Code:        "welcome10",
		Kind:        domain.KindPercent,
		Value:       10,
		MinSubtotal: 5000,
		MaxDiscount: 2000,
		ValidFrom:   baseTime,
		ValidUntil:  baseTime.Add(24 * time.Hour),
		Quota:       100,
		PerAccount:  1,
	}
	twice := terms
	twice.PerAccount = 2
	creating := func(terms domain.Terms, view usecase.VoucherView, err error) func(f *fixture) {
		return func(f *fixture) { f.useCases.EXPECT().CreateVoucher(gomock.Any(), terms).Return(view, err) }
	}
	failing := func(name string, err error, want outcome) exchange {
		return exchange{
			name:   name,
			target: target,
			body:   voucherBody,
			mock:   creating(terms, usecase.VoucherView{}, err),
			want:   want,
		}
	}
	invalid := func(field string) outcome { return outcome{status: 422, code: "validation_failed", field: field} }
	checkExchanges(t, http.MethodPost, []exchange{
		{
			name:   "a voucher is created",
			target: target,
			body:   voucherBody,
			mock:   creating(terms, viewFixture(), nil),
			want:   outcome{status: 201, body: voucherJSON},
		},
		{
			name:   "the uses per account are passed on",
			target: target,
			body:   strings.Replace(voucherBody, `"quota":100`, `"quota":100,"per_account":2`, 1),
			mock:   creating(twice, viewFixture(), nil),
			want:   outcome{status: 201, body: voucherJSON},
		},
		{
			name:   "a missing code is refused before the use case is called",
			target: target,
			body:   strings.Replace(voucherBody, `"code":"welcome10",`, "", 1),
			want:   invalid("code"),
		},
		{
			name:   "a time that is not one is malformed",
			target: target,
			body:   strings.Replace(voucherBody, "2026-12-28T09:00:00Z", "tomorrow", 1),
			want:   outcome{status: 400, code: "malformed_json"},
		},
		failing("a refused code names its field", domain.ErrInvalidCode, invalid("code")),
		failing("a refused kind names its field", domain.ErrInvalidKind, invalid("kind")),
		failing("a refused value names its field", domain.ErrInvalidValue, invalid("value")),
		failing("a refused minimum names its field", domain.ErrInvalidMinSubtotal, invalid("min_subtotal")),
		failing("a refused maximum names its field", domain.ErrInvalidMaxDiscount, invalid("max_discount")),
		failing("a refused window names its end", domain.ErrInvalidWindow, invalid("valid_until")),
		failing("a refused quota names its field", domain.ErrInvalidQuota, invalid("quota")),
		failing("a refused account limit names its field", domain.ErrInvalidPerAccount, invalid("per_account")),
		failing("a code in use is a conflict", domain.ErrCodeTaken, outcome{status: 409, code: "voucher_code_taken"}),
		failing("an unexpected error is an internal error that does not leak its cause", errStoreDown,
			outcome{status: 500, code: "internal", logged: "10.0.0.1"}),
	})
}
