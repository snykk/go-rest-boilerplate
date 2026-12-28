package usecase

import (
	"context"
	"log/slog"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/domain"
)

// releaseTimeout bounds giving back what a failed checkout held.
const releaseTimeout = 5 * time.Second

// CheckoutInput asks to order what is in the account's cart. VoucherCode may be empty.
type CheckoutInput struct {
	AccountID   string
	AddressID   string
	VoucherCode string
}

// Checkout turns the account's cart into a pending order at the prices of now, and announces it. It holds the voucher
// and the stock first, so the order is placed only with both; when it then fails it gives them back, even when the
// caller has gone, and what it cannot give back is released once the payment window has passed.
//
// It returns domain.ErrCartEmpty, a *domain.ProductUnavailableError, domain.ErrAddressNotFound, a voucher error
// (domain.ErrVoucherNotFound, domain.ErrVoucherNotApplicable, domain.ErrVoucherExhausted or
// domain.ErrVoucherAlreadyUsed), a *domain.OutOfStockError, and the error of a store or of another module when it
// fails.
func (u *OrderUsecase) Checkout(ctx context.Context, input CheckoutInput) (OrderView, error) {
	cart, err := u.priceCart(ctx, input.AccountID)
	if err != nil {
		return OrderView{}, err
	}
	address, err := u.deps.Addresses.Address(ctx, input.AccountID, input.AddressID)
	if err != nil {
		return OrderView{}, err
	}

	orderID, now := u.deps.IDs.NewID(), u.deps.Clock.Now()
	expiresAt := now.Add(u.deps.PaymentWindow)
	var discount Discount
	if input.VoucherCode != "" {
		discount, err = u.deps.Vouchers.Hold(ctx, HoldRequest{
			Code:      input.VoucherCode,
			AccountID: input.AccountID,
			OrderID:   orderID,
			Subtotal:  cart.subtotal,
			ExpiresAt: expiresAt,
		})
		if err != nil {
			return OrderView{}, err
		}
	}
	if err := u.deps.Stock.Reserve(ctx, orderID, cart.items, expiresAt); err != nil {
		u.releaseVoucher(ctx, orderID, discount)
		return OrderView{}, err
	}

	order, err := u.place(ctx, domain.Draft{
		ID:          orderID,
		AccountID:   input.AccountID,
		Lines:       cart.lines,
		Currency:    cart.currency,
		VoucherCode: discount.Code,
		Discount:    discount.Amount,
		Address:     address,
		ExpiresAt:   expiresAt,
	}, now)
	if err != nil {
		u.releaseStock(ctx, orderID)
		u.releaseVoucher(ctx, orderID, discount)
		return OrderView{}, err
	}
	return viewOf(order), nil
}

// place stores the order of draft and announces it, both or neither.
func (u *OrderUsecase) place(ctx context.Context, draft domain.Draft, now time.Time) (*domain.Order, error) {
	order, err := domain.NewOrder(draft, now)
	if err != nil {
		return nil, err
	}
	err = u.deps.Unit.Do(ctx, func(repositories Repositories) error {
		if err := repositories.Orders.Create(ctx, order); err != nil {
			return err
		}
		return repositories.Events.Placed(ctx, u.placed(order.Stored()))
	})
	if err != nil {
		return nil, err
	}
	return order, nil
}

func (u *OrderUsecase) placed(order domain.OrderStored) contract.OrderPlaced {
	lines := make([]contract.Line, len(order.Lines))
	for i, line := range order.Lines {
		lines[i] = contract.Line{ProductID: line.ProductID, Quantity: line.Quantity, UnitPrice: line.UnitPrice}
	}
	return contract.OrderPlaced{
		EventID:     u.deps.IDs.NewID(),
		OrderID:     order.ID,
		AccountID:   order.AccountID,
		At:          order.PlacedAt,
		Lines:       lines,
		Subtotal:    order.Subtotal,
		Discount:    order.Discount,
		Total:       order.Total,
		Currency:    order.Currency,
		VoucherCode: order.VoucherCode,
	}
}

// releaseVoucher gives back the voucher the order holds, if it holds one.
func (u *OrderUsecase) releaseVoucher(ctx context.Context, orderID string, discount Discount) {
	if discount.Code != "" {
		u.release(ctx, orderID, "voucher", u.deps.Vouchers.Release)
	}
}

func (u *OrderUsecase) releaseStock(ctx context.Context, orderID string) {
	u.release(ctx, orderID, "stock", u.deps.Stock.Release)
}

// release gives back what the order holds, also when ctx has ended. A failure is logged and left to the job that
// releases what expired.
func (u *OrderUsecase) release(
	ctx context.Context, orderID, held string, give func(ctx context.Context, orderID string) error,
) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), releaseTimeout)
	defer cancel()

	if err := give(ctx, orderID); err != nil {
		u.deps.Log.WarnContext(ctx, "checkout hold not released", slog.String("held", held),
			slog.String("order_id", orderID), slog.String("error", err.Error()))
	}
}
