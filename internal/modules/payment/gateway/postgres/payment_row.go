package postgres

import (
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/domain"
)

const paymentColumns = `id, order_id, account_id, amount, currency, state, intent_id, confirm_url, failure_reason,
	created_at, check_at`

type paymentRow struct {
	ID            string    `db:"id"`
	OrderID       string    `db:"order_id"`
	AccountID     string    `db:"account_id"`
	Amount        int64     `db:"amount"`
	Currency      string    `db:"currency"`
	State         string    `db:"state"`
	IntentID      string    `db:"intent_id"`
	ConfirmURL    string    `db:"confirm_url"`
	FailureReason string    `db:"failure_reason"`
	CreatedAt     time.Time `db:"created_at"`
	CheckAt       time.Time `db:"check_at"`
}

func (r paymentRow) toDomain() *domain.Payment {
	return domain.RestorePayment(domain.PaymentStored{
		ID:            r.ID,
		OrderID:       r.OrderID,
		AccountID:     r.AccountID,
		Amount:        r.Amount,
		Currency:      r.Currency,
		State:         domain.State(r.State),
		IntentID:      r.IntentID,
		ConfirmURL:    r.ConfirmURL,
		FailureReason: r.FailureReason,
		CreatedAt:     r.CreatedAt.UTC(),
		CheckAt:       r.CheckAt.UTC(),
	})
}
