package usecase

import "context"

// PreviewView is what a checkout would cost now. Amounts are in the minor unit of Currency.
type PreviewView struct {
	Lines    []LineView
	Currency string
	Subtotal int64
	// VoucherCode is empty when no voucher was asked for.
	VoucherCode string
	Discount    int64
	Total       int64
}

// Preview returns what the account's cart costs now, with the discount of the voucher with the code unless the code is
// empty. It holds nothing, so a checkout may still find less stock or no use of the voucher left. It returns the errors
// of Checkout that concern the cart and the voucher.
func (u *OrderUsecase) Preview(ctx context.Context, accountID, voucherCode string) (PreviewView, error) {
	cart, err := u.priceCart(ctx, accountID)
	if err != nil {
		return PreviewView{}, err
	}

	var discount Discount
	if voucherCode != "" {
		discount, err = u.deps.Vouchers.Quote(ctx, voucherCode, accountID, cart.subtotal)
		if err != nil {
			return PreviewView{}, err
		}
	}
	return PreviewView{
		Lines:       lineViewsOf(cart.lines),
		Currency:    cart.currency,
		Subtotal:    cart.subtotal,
		VoucherCode: discount.Code,
		Discount:    discount.Amount,
		Total:       cart.subtotal - discount.Amount,
	}, nil
}
