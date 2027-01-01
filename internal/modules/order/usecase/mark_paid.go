package usecase

import (
	"context"
	"log/slog"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/domain"
)

// PaymentEvent is an event about a payment that the module reacts to.
type PaymentEvent struct {
	// ID identifies the event: handled again, it changes nothing.
	ID        string
	OrderID   string
	PaymentID string
	// Amount is what was paid or given back, in the minor unit of the order's currency; 0 for a payment that failed.
	Amount int64
}

// MarkPaid makes the order of a payment that succeeded paid and announces it, both or neither, and returns the order
// and whether this event paid it. An order past its expiry that was not cancelled yet is paid as well. A cancelled one
// stays cancelled: the payment is recorded on it and its refund requested, both or neither. An order paid before and an
// event handled before change nothing; for the latter the order returned is empty. It returns domain.ErrOrderNotFound
// for an unknown order, and the store's error when it fails.
func (u *OrderUsecase) MarkPaid(ctx context.Context, event PaymentEvent) (order OrderView, paid bool, err error) {
	now := u.deps.Clock.Now()
	err = u.deps.Unit.Do(ctx, func(repositories Repositories) error {
		seen, err := repositories.Inbox.Seen(ctx, event.ID)
		if err != nil || seen {
			return err
		}
		changed, err := repositories.Orders.Update(ctx, event.OrderID, func(order *domain.Order) error {
			paid = order.Pay(event.PaymentID, now)
			return nil
		})
		if err != nil {
			return err
		}
		order = viewOf(changed)
		switch {
		case paid:
			return repositories.Events.Paid(ctx, u.paid(changed.Stored()))
		case order.State == domain.StateCancelled:
			return repositories.Events.RefundRequested(ctx, contract.OrderRefundRequested{
				EventID:   u.deps.IDs.NewID(),
				OrderID:   order.ID,
				PaymentID: event.PaymentID,
				At:        now,
				Amount:    event.Amount,
				Currency:  order.Currency,
				Reason:    contract.RefundReasonOrderCancelled,
			})
		default:
			return nil
		}
	})
	if err != nil {
		return OrderView{}, false, err
	}

	attrs := []any{slog.String("order_id", event.OrderID), slog.String("payment_id", event.PaymentID)}
	switch {
	case order.State == domain.StateCancelled:
		u.deps.Log.InfoContext(ctx, "late payment to be refunded", attrs...)
	case !paid:
		u.deps.Log.DebugContext(ctx, "payment event changed no order", attrs...)
	}
	return order, paid, nil
}

func (u *OrderUsecase) paid(order domain.OrderStored) contract.OrderPaid {
	return contract.OrderPaid{
		EventID:   u.deps.IDs.NewID(),
		OrderID:   order.ID,
		AccountID: order.AccountID,
		At:        order.History[len(order.History)-1].At,
		PaymentID: order.PaymentID,
		Lines:     eventLinesOf(order.Lines),
		Subtotal:  order.Subtotal,
		Discount:  order.Discount,
		Total:     order.Total,
		Currency:  order.Currency,
	}
}
