package rest_test

import (
	"net/http"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/usecase"
)

// GET /vouchers returns the page asked for, and refuses bounds that are not whole numbers of 0 or more before the use
// case is called.
func TestHandlerListVouchers(t *testing.T) {
	listing := func(limit, offset int, page usecase.VoucherPage, err error) func(f *fixture) {
		return func(f *fixture) { f.useCases.EXPECT().ListVouchers(gomock.Any(), limit, offset).Return(page, err) }
	}
	refused := outcome{status: 400, code: "invalid_query"}
	checkExchanges(t, http.MethodGet, []exchange{
		{
			name:   "a page is returned with the use of each voucher",
			target: target + "?limit=5&offset=10",
			mock: listing(5, 10, usecase.VoucherPage{
				Items:  []usecase.VoucherView{viewFixture()},
				Total:  11,
				Limit:  5,
				Offset: 10,
			}, nil),
			want: outcome{status: 200, body: `{"items":[` + voucherJSON + `],"total":11,"limit":5,"offset":10}`},
		},
		{
			name:   "an empty page is an empty array, not null",
			target: target,
			mock:   listing(0, 0, usecase.VoucherPage{Limit: 20}, nil),
			want:   outcome{status: 200, body: `{"items":[],"total":0,"limit":20,"offset":0}`},
		},
		{name: "a negative limit is refused", target: target + "?limit=-1", want: refused},
		{name: "an offset that is not a number is refused", target: target + "?offset=x", want: refused},
		{
			name:   "an unexpected error is an internal error that does not leak its cause",
			target: target,
			mock:   listing(0, 0, usecase.VoucherPage{}, errStoreDown),
			want:   outcome{status: 500, code: "internal", logged: "10.0.0.1"},
		},
	})
}
