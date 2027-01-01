package usecase

import (
	"context"

	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/domain"
)

// Cancel gives back the voucher of a cancelled order, whether or not MarkOrdered has seen the order. One already
// redeemed or released stays as it is, and an order with no voucher is left alone. It returns the store's error when it
// fails.
func (u *HoldUsecase) Cancel(ctx context.Context, event OrderEvent) error {
	_, _, err := u.react(ctx, event, always((*domain.Hold).Cancel))
	return err
}
