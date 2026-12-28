package voucher

import (
	"context"
	"errors"

	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/usecase"
)

//go:generate go tool mockgen -source=api.go -destination=api_mock_test.go -package=voucher_test

// Holder is what API needs from the hold use cases.
type Holder interface {
	// Quote returns what the voucher with the code would take off subtotal now for the account.
	Quote(ctx context.Context, code, accountID string, subtotal int64) (usecase.DiscountView, error)
	// Hold holds one use of the voucher with the code for the order of request.
	Hold(ctx context.Context, code string, request domain.HoldRequest) (usecase.DiscountView, error)
	// Release gives back the voucher of an order that was never placed.
	Release(ctx context.Context, orderID string) error
}

// API is what other modules may call on the voucher module, each through a gateway of its own. It is safe for
// concurrent use.
type API struct {
	holds Holder
}

// NewAPI returns an API over holds.
func NewAPI(holds Holder) *API {
	return &API{holds: holds}
}

// Quote returns what the voucher with the code, in any case, would take off subtotal now for the account, without
// holding anything. It returns contract.ErrNotFound, contract.ErrNotApplicable, contract.ErrAccountLimit or
// contract.ErrExhausted when the voucher cannot be used, and the store's error when it fails.
func (a *API) Quote(ctx context.Context, code, accountID string, subtotal int64) (contract.Discount, error) {
	view, err := a.holds.Quote(ctx, code, accountID, subtotal)
	if err != nil {
		return contract.Discount{}, translate(err)
	}
	return contract.Discount(view), nil
}

// Hold holds one use of the voucher for the order of request, whose IDs are UUIDs, and returns the discount. Once
// request.ExpiresAt has passed the use is given back, unless the order was placed by then. An order that already holds
// a voucher gets the discount it holds. It returns the errors of Quote.
func (a *API) Hold(ctx context.Context, request contract.HoldRequest) (contract.Discount, error) {
	view, err := a.holds.Hold(ctx, request.Code, domain.HoldRequest{
		OrderID:   request.OrderID,
		AccountID: request.AccountID,
		Subtotal:  request.Subtotal,
		ExpiresAt: request.ExpiresAt,
	})
	if err != nil {
		return contract.Discount{}, translate(err)
	}
	return contract.Discount(view), nil
}

// Release gives back the voucher the order holds when it was never placed, for a checkout that failed after Hold. An
// order that was placed keeps it, and one that holds none is left alone.
func (a *API) Release(ctx context.Context, orderID string) error {
	return a.holds.Release(ctx, orderID)
}

// translate returns the contract's error for the domain error err is, and any other err as it is.
func translate(err error) error {
	for refused, answer := range map[error]error{
		domain.ErrVoucherNotFound: contract.ErrNotFound,
		domain.ErrNotApplicable:   contract.ErrNotApplicable,
		domain.ErrAccountLimit:    contract.ErrAccountLimit,
		domain.ErrExhausted:       contract.ErrExhausted,
	} {
		if errors.Is(err, refused) {
			return answer
		}
	}
	return err
}
