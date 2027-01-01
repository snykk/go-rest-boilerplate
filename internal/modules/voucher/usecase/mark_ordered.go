package usecase

import (
	"context"

	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/domain"
)

// MarkOrdered keeps the voucher of a placed order until the order is paid or cancelled. One already redeemed or
// released stays as it is, and an order with no voucher is left alone. It returns the store's error when it fails.
func (u *HoldUsecase) MarkOrdered(ctx context.Context, event OrderEvent) error {
	_, _, err := u.react(ctx, event, always((*domain.Hold).MarkOrdered))
	return err
}
