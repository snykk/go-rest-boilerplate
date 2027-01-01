package usecase

import (
	"context"

	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/domain"
)

// Return gives back the voucher of a refunded order, so it can be used again. It returns domain.ErrNotRedeemed while
// Redeem has not seen the payment of the order, so that the event comes again after it. An order with no voucher is
// left alone. It returns the store's error when it fails.
func (u *HoldUsecase) Return(ctx context.Context, event OrderEvent) error {
	_, _, err := u.react(ctx, event, (*domain.Hold).Return)
	return err
}
