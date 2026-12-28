package rest_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/usecase"
)

const (
	checkoutTarget = "/v1/checkout"
	checkoutBody   = `{"address_id":"address-1","voucher_code":"welcome10"}`
)

// checkoutReturns expects the checkout of checkoutBody.
func checkoutReturns(view usecase.OrderView, err error) func(f *fixture) {
	return func(f *fixture) {
		f.useCases.EXPECT().Checkout(gomock.Any(), usecase.CheckoutInput{
			AccountID:   accountID,
			AddressID:   "address-1",
			VoucherCode: "welcome10",
		}).Return(view, err)
	}
}

// POST /checkout answers 201 with the order, or the problem of what stands in its way: 422 for a value the customer can
// correct, 409 with its own code for the state of the store.
func TestHandlerCheckout(t *testing.T) {
	refused := func(name string, err error, want outcome) exchange {
		return exchange{
			name:   name,
			target: checkoutTarget,
			body:   checkoutBody,
			mock:   checkoutReturns(usecase.OrderView{}, err),
			want:   want,
		}
	}
	conflict := func(code string) outcome { return outcome{status: http.StatusConflict, code: code} }
	invalid := func(field string) outcome {
		return outcome{status: http.StatusUnprocessableEntity, code: "validation_failed", field: field}
	}
	checkExchanges(t, http.MethodPost, []exchange{
		{
			name:   "an order placed",
			target: checkoutTarget,
			body:   checkoutBody,
			mock:   checkoutReturns(viewFixture(), nil),
			want:   outcome{status: http.StatusCreated, body: orderJSON},
		},
		{name: "no address", target: checkoutTarget, body: `{}`, want: invalid("address_id")},
		{
			name:   "a body that is not JSON",
			target: checkoutTarget,
			body:   `order`,
			want:   outcome{status: http.StatusBadRequest, code: "malformed_json"},
		},
		refused("an address of someone else", domain.ErrAddressNotFound, invalid("address_id")),
		refused("an unknown voucher", domain.ErrVoucherNotFound, invalid("voucher_code")),
		refused("a voucher that does not apply", domain.ErrVoucherNotApplicable, invalid("voucher_code")),
		refused("a voucher with no use left", domain.ErrVoucherExhausted, conflict("voucher_exhausted")),
		refused("a voucher the account used", domain.ErrVoucherAlreadyUsed, conflict("voucher_already_used")),
		refused("an empty cart", domain.ErrCartEmpty, conflict("cart_empty")),
		refused("a product no longer sold", &domain.ProductUnavailableError{ProductIDs: []string{productID}},
			conflict("product_unavailable")),
		refused("a product out of stock", &domain.OutOfStockError{ProductIDs: []string{productID}},
			conflict("out_of_stock")),
		refused("a store failure", errStoreDown,
			outcome{status: http.StatusInternalServerError, code: "internal", logged: "10.0.0.1"}),
		{
			name:   "no caller",
			target: "/open/checkout",
			body:   checkoutBody,
			want:   outcome{status: http.StatusUnauthorized, code: "unauthenticated"},
		},
	})
}

// The problems about products name them, so a client can point at the lines of the cart.
func TestHandlerCheckoutNamesProducts(t *testing.T) {
	tCases := []struct {
		name string
		err  error
	}{
		{name: "no longer sold", err: &domain.ProductUnavailableError{ProductIDs: []string{"mug", "teapot"}}},
		{name: "out of stock", err: &domain.OutOfStockError{ProductIDs: []string{"mug", "teapot"}}},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			checkoutReturns(usecase.OrderView{}, tc.err)(f)
			recorder := httptest.NewRecorder()

			f.handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, checkoutTarget, strings.NewReader(checkoutBody)))

			if want := `"detail":"` + tc.name + `: mug, teapot"`; !strings.Contains(recorder.Body.String(), want) {
				t.Errorf("body = %s, want it to hold %s", recorder.Body, want)
			}
		})
	}
}
