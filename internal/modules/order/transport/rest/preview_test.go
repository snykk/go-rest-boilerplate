package rest_test

import (
	"net/http"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/usecase"
)

// POST /checkout/preview prices the caller's cart, with a voucher when the body names one.
func TestHandlerPreview(t *testing.T) {
	const target = "/v1/checkout/preview"
	returns := func(voucher string, view usecase.PreviewView, err error) func(f *fixture) {
		return func(f *fixture) {
			f.useCases.EXPECT().Preview(gomock.Any(), accountID, voucher).Return(view, err)
		}
	}
	checkExchanges(t, http.MethodPost, []exchange{
		{
			name:   "with a voucher",
			target: target,
			body:   `{"voucher_code":"welcome10"}`,
			mock: returns("welcome10", usecase.PreviewView{
				Lines:       lineViews(),
				Currency:    "USD",
				Subtotal:    2500,
				VoucherCode: "WELCOME10",
				Discount:    250,
				Total:       2250,
			}, nil),
			want: outcome{status: http.StatusOK, body: `{"lines":` + linesJSON +
				`,"currency":"USD","subtotal":2500,"voucher_code":"WELCOME10","discount":250,"total":2250}`},
		},
		{
			name:   "without a voucher",
			target: target,
			body:   `{}`,
			mock:   returns("", usecase.PreviewView{Lines: lineViews(), Currency: "USD", Subtotal: 2500, Total: 2500}, nil),
			want: outcome{status: http.StatusOK, body: `{"lines":` + linesJSON +
				`,"currency":"USD","subtotal":2500,"discount":0,"total":2500}`},
		},
		{
			name:   "an empty cart",
			target: target,
			body:   `{}`,
			mock:   returns("", usecase.PreviewView{}, domain.ErrCartEmpty),
			want:   outcome{status: http.StatusConflict, code: "cart_empty"},
		},
		{
			name:   "an unknown voucher",
			target: target,
			body:   `{"voucher_code":"NONE"}`,
			mock:   returns("NONE", usecase.PreviewView{}, domain.ErrVoucherNotFound),
			want:   outcome{status: http.StatusUnprocessableEntity, code: "validation_failed", field: "voucher_code"},
		},
		{
			name:   "a body that is not JSON",
			target: target,
			body:   `voucher`,
			want:   outcome{status: http.StatusBadRequest, code: "malformed_json"},
		},
		{
			name:   "a store failure",
			target: target,
			body:   `{}`,
			mock:   returns("", usecase.PreviewView{}, errStoreDown),
			want:   outcome{status: http.StatusInternalServerError, code: "internal", logged: "10.0.0.1"},
		},
		{
			name:   "no caller",
			target: "/open/checkout/preview",
			body:   `{}`,
			want:   outcome{status: http.StatusUnauthorized, code: "unauthenticated"},
		},
	})
}
