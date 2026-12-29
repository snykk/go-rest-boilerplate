package usecase

import (
	"context"

	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/domain"
)

// Hold holds one use of the voucher with the code, in any case, for the order of request until it expires, and returns
// the discount; the hold outlives its expiry once MarkOrdered has seen the order. An order that already holds a voucher
// gets the discount it holds. It returns the errors of Quote.
func (u *HoldUsecase) Hold(ctx context.Context, code string, request domain.HoldRequest) (DiscountView, error) {
	hold, err := u.holds.Create(ctx, domain.NormalizeCode(code), request.OrderID, request.AccountID,
		func(voucher *domain.Voucher, accountUses int) (*domain.Hold, error) {
			return voucher.Hold(request, accountUses, u.clock.Now())
		})
	if err != nil {
		return DiscountView{}, err
	}
	return DiscountView{Code: hold.Code(), Amount: hold.Discount()}, nil
}
