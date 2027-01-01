package usecase

import (
	"context"
	"log/slog"

	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/domain"
)

// Redeem counts the voucher of a paid order as used, whether or not MarkOrdered has seen the order. It reports
// overused, and logs it at ERROR, when the hold had been released, so another order may have taken its use. An order
// with no voucher is left alone. It returns the store's error when it fails.
func (u *HoldUsecase) Redeem(ctx context.Context, event OrderEvent) (overused bool, err error) {
	before, _, err := u.react(ctx, event, always((*domain.Hold).Redeem))
	if err != nil {
		return false, err
	}

	if before != domain.StateReleased {
		return false, nil
	}
	u.log.ErrorContext(ctx, "voucher overused", slog.String("order_id", event.OrderID))
	return true, nil
}
