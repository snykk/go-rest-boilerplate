package usecase

import (
	"context"
	"log/slog"

	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/domain"
)

// OrderEvent is an event about an order that the module reacts to.
type OrderEvent struct {
	// ID identifies the event: handled again, it changes nothing.
	ID      string
	OrderID string
}

// ReservationDeps are the ports a ReservationUsecase works with.
type ReservationDeps struct {
	Reservations ReservationRepository
	Unit         UnitOfWork
	Clock        Clock
	IDs          IDGenerator
	Log          *slog.Logger
}

// ReservationUsecase runs the use cases on the stock orders reserve. It is safe for concurrent use when its ports are.
type ReservationUsecase struct {
	reservations ReservationRepository
	unit         UnitOfWork
	clock        Clock
	announce     announcer
	log          *slog.Logger
}

// NewReservationUsecase returns a ReservationUsecase working with deps.
func NewReservationUsecase(deps ReservationDeps) *ReservationUsecase {
	return &ReservationUsecase{
		reservations: deps.Reservations,
		unit:         deps.Unit,
		clock:        deps.Clock,
		announce:     announcer{clock: deps.Clock, ids: deps.IDs},
		log:          deps.Log,
	}
}

// react applies change to the reservation of event's order once, however often the event comes, and returns the
// states before and after. For an event handled before, both are "". When change returns an error, react returns it
// and the event counts as not handled, so it may come again.
func (u *ReservationUsecase) react(
	ctx context.Context, event OrderEvent, change func(reservation *domain.Reservation) error,
) (before, after domain.ReservationState, err error) {
	err = u.unit.Do(ctx, func(repositories Repositories) error {
		seen, err := repositories.Inbox.Seen(ctx, event.ID)
		if err != nil || seen {
			return err
		}
		return u.update(ctx, repositories, event.OrderID, func(reservation *domain.Reservation) error {
			before = reservation.State()
			if err := change(reservation); err != nil {
				return err
			}
			after = reservation.State()
			return nil
		})
	})
	if err != nil {
		return "", "", err
	}

	if before == after {
		u.log.DebugContext(ctx, "order event changed no reservation",
			slog.String("order_id", event.OrderID), slog.String("state", string(after)))
	}
	return before, after, nil
}

// update applies change to the order's reservation and announces the products it made available, in the unit of work of
// repositories.
func (u *ReservationUsecase) update(
	ctx context.Context, repositories Repositories, orderID string, change func(reservation *domain.Reservation) error,
) error {
	updates, err := repositories.Reservations.Update(ctx, orderID, change)
	if err != nil {
		return err
	}
	return u.announce.available(ctx, repositories.Events, updates...)
}

// always returns change as one that is never refused.
func always(change func(reservation *domain.Reservation)) func(reservation *domain.Reservation) error {
	return func(reservation *domain.Reservation) error {
		change(reservation)
		return nil
	}
}
