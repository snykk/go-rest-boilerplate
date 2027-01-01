package postgres

import (
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/domain"
)

const orderColumns = `id, account_id, state, currency, subtotal, voucher_code, discount, total, recipient, phone,
	street, city, postal_code, delivery_note, payment_id, tracking, placed_at, expires_at`

type orderRow struct {
	ID           string    `db:"id"`
	AccountID    string    `db:"account_id"`
	State        string    `db:"state"`
	Currency     string    `db:"currency"`
	Subtotal     int64     `db:"subtotal"`
	VoucherCode  string    `db:"voucher_code"`
	Discount     int64     `db:"discount"`
	Total        int64     `db:"total"`
	Recipient    string    `db:"recipient"`
	Phone        string    `db:"phone"`
	Street       string    `db:"street"`
	City         string    `db:"city"`
	PostalCode   string    `db:"postal_code"`
	DeliveryNote string    `db:"delivery_note"`
	PaymentID    string    `db:"payment_id"`
	Tracking     string    `db:"tracking"`
	PlacedAt     time.Time `db:"placed_at"`
	ExpiresAt    time.Time `db:"expires_at"`
}

func (r orderRow) toDomain(lines []domain.Line, history []domain.HistoryEntry) *domain.Order {
	return domain.RestoreOrder(domain.OrderStored{
		ID:          r.ID,
		AccountID:   r.AccountID,
		State:       domain.State(r.State),
		Lines:       lines,
		Currency:    r.Currency,
		Subtotal:    r.Subtotal,
		VoucherCode: r.VoucherCode,
		Discount:    r.Discount,
		Total:       r.Total,
		Address: domain.Address{
			Recipient:  r.Recipient,
			Phone:      r.Phone,
			Street:     r.Street,
			City:       r.City,
			PostalCode: r.PostalCode,
			Note:       r.DeliveryNote,
		},
		PaymentID: r.PaymentID,
		Tracking:  r.Tracking,
		PlacedAt:  r.PlacedAt.UTC(),
		ExpiresAt: r.ExpiresAt.UTC(),
		History:   history,
	})
}

type lineRow struct {
	OrderID   string `db:"order_id"`
	ProductID string `db:"product_id"`
	Name      string `db:"name"`
	Quantity  int    `db:"quantity"`
	UnitPrice int64  `db:"unit_price"`
}

func (r lineRow) toDomain() domain.Line {
	return domain.Line{ProductID: r.ProductID, Name: r.Name, Quantity: r.Quantity, UnitPrice: r.UnitPrice}
}

type historyRow struct {
	OrderID string    `db:"order_id"`
	State   string    `db:"state"`
	Note    string    `db:"note"`
	At      time.Time `db:"at"`
}

func (r historyRow) toDomain() domain.HistoryEntry {
	return domain.HistoryEntry{State: domain.State(r.State), Note: r.Note, At: r.At.UTC()}
}
