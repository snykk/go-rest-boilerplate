// Package voucher gives the order module the discounts of vouchers, by calling the voucher module's API: an
// anti-corruption layer that keeps that module's model out of this one.
package voucher

import (
	"context"
	"errors"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/contract"
)

//go:generate go tool mockgen -source=vouchers.go -destination=vouchers_mock_test.go -package=voucher_test

// API is the part of the voucher module's API that Vouchers calls. A voucher that cannot be used is
// contract.ErrNotFound, contract.ErrNotApplicable, contract.ErrExhausted or contract.ErrAccountLimit.
type API interface {
	// Quote returns what the voucher with the code would take off subtotal now for the account.
	Quote(ctx context.Context, code, accountID string, subtotal int64) (contract.Discount, error)
	// Hold holds a use of a voucher for an order and returns the discount.
	Hold(ctx context.Context, request contract.HoldRequest) (contract.Discount, error)
	// Release gives back what the order holds, unless the order was placed.
	Release(ctx context.Context, orderID string) error
}

// Vouchers implements usecase.Vouchers over the voucher module's API. It is safe for concurrent use when its API is.
type Vouchers struct {
	api API
}

var _ usecase.Vouchers = (*Vouchers)(nil)

// NewVouchers returns Vouchers that call api.
func NewVouchers(api API) *Vouchers {
	return &Vouchers{api: api}
}

// Quote returns what the voucher with the code would take off subtotal now for the account. It returns the module's own
// error for a voucher that cannot be used, or the API's error.
func (v *Vouchers) Quote(ctx context.Context, code, accountID string, subtotal int64) (usecase.Discount, error) {
	discount, err := v.api.Quote(ctx, code, accountID, subtotal)
	if err != nil {
		return usecase.Discount{}, translate(err)
	}
	return usecase.Discount(discount), nil
}

// Hold holds a use of the voucher for the order of request and returns the discount. It returns the errors Quote does.
func (v *Vouchers) Hold(ctx context.Context, request usecase.HoldRequest) (usecase.Discount, error) {
	discount, err := v.api.Hold(ctx, contract.HoldRequest(request))
	if err != nil {
		return usecase.Discount{}, translate(err)
	}
	return usecase.Discount(discount), nil
}

// Release gives back what the order holds, unless the order was placed, or returns the API's error.
func (v *Vouchers) Release(ctx context.Context, orderID string) error {
	return v.api.Release(ctx, orderID)
}

func translate(err error) error {
	switch {
	case errors.Is(err, contract.ErrNotFound):
		return domain.ErrVoucherNotFound
	case errors.Is(err, contract.ErrNotApplicable):
		return domain.ErrVoucherNotApplicable
	case errors.Is(err, contract.ErrExhausted):
		return domain.ErrVoucherExhausted
	case errors.Is(err, contract.ErrAccountLimit):
		return domain.ErrVoucherAlreadyUsed
	}
	return err
}
