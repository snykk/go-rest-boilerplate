package usecase

import (
	"context"
	"errors"
	"log/slog"

	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/domain"
)

// DiscountView is what a voucher takes off an order, in the minor unit of the store's currency.
type DiscountView struct {
	Code   string
	Amount int64
}

// OrderEvent is an event about an order that the module reacts to.
type OrderEvent struct {
	// ID identifies the event: handled again, it changes nothing.
	ID      string
	OrderID string
}

// HoldDeps are the ports a HoldUsecase works with.
type HoldDeps struct {
	Vouchers VoucherRepository
	Holds    HoldRepository
	Unit     UnitOfWork
	Clock    Clock
	Log      *slog.Logger
}

// HoldUsecase runs the use cases on the vouchers orders use. It is safe for concurrent use when its ports are.
type HoldUsecase struct {
	vouchers VoucherRepository
	holds    HoldRepository
	unit     UnitOfWork
	clock    Clock
	log      *slog.Logger
}

// NewHoldUsecase returns a HoldUsecase working with deps.
func NewHoldUsecase(deps HoldDeps) *HoldUsecase {
	return &HoldUsecase{
		vouchers: deps.Vouchers,
		holds:    deps.Holds,
		unit:     deps.Unit,
		clock:    deps.Clock,
		log:      deps.Log,
	}
}

// react applies change to the hold of event's order once, however often the event comes, and returns the states before
// and after. For an event handled before, and for an order that holds no voucher, both are "". When change returns an
// error, react returns it and the event counts as not handled, so it may come again.
func (u *HoldUsecase) react(
	ctx context.Context, event OrderEvent, change func(hold *domain.Hold) error,
) (before, after domain.HoldState, err error) {
	err = u.unit.Do(ctx, func(repositories Repositories) error {
		seen, err := repositories.Inbox.Seen(ctx, event.ID)
		if err != nil || seen {
			return err
		}
		err = repositories.Holds.Update(ctx, event.OrderID, func(hold *domain.Hold) error {
			before = hold.State()
			if err := change(hold); err != nil {
				return err
			}
			after = hold.State()
			return nil
		})
		if errors.Is(err, domain.ErrHoldNotFound) {
			return nil
		}
		return err
	})
	if err != nil {
		return "", "", err
	}

	if before == after {
		u.log.DebugContext(ctx, "order event changed no voucher hold",
			slog.String("order_id", event.OrderID), slog.String("state", string(after)))
	}
	return before, after, nil
}

// always returns change as one that is never refused.
func always(change func(hold *domain.Hold)) func(hold *domain.Hold) error {
	return func(hold *domain.Hold) error {
		change(hold)
		return nil
	}
}
