package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/database"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
)

// RefundRepo stores refunds in the payment_refunds table, one per payment. IDs are UUIDs, and times are read back in UTC.
type RefundRepo struct {
	db database.Querier
}

var _ usecase.RefundRepository = (*RefundRepo)(nil)

// NewRefundRepo returns a RefundRepo that runs its queries on querier.
func NewRefundRepo(querier database.Querier) *RefundRepo {
	return &RefundRepo{db: querier}
}

const refundColumns = `id, payment_id, amount, currency, reason, state, provider_id, failure_reason, created_at`

type refundRow struct {
	ID            string    `db:"id"`
	PaymentID     string    `db:"payment_id"`
	Amount        int64     `db:"amount"`
	Currency      string    `db:"currency"`
	Reason        string    `db:"reason"`
	State         string    `db:"state"`
	ProviderID    string    `db:"provider_id"`
	FailureReason string    `db:"failure_reason"`
	CreatedAt     time.Time `db:"created_at"`
}

func (r refundRow) toDomain() *domain.Refund {
	return domain.RestoreRefund(domain.RefundStored{
		ID:            r.ID,
		PaymentID:     r.PaymentID,
		Amount:        r.Amount,
		Currency:      r.Currency,
		Reason:        r.Reason,
		State:         domain.RefundState(r.State),
		ProviderID:    r.ProviderID,
		FailureReason: r.FailureReason,
		CreatedAt:     r.CreatedAt.UTC(),
	})
}

// queryRefund returns the one refund query selects.
func queryRefund(
	ctx context.Context, querier database.Querier, operation, query string, args ...any,
) (*domain.Refund, error) {
	rows, err := querier.Query(ctx, query, args...)
	if err != nil {
		return nil, errstack.Wrap(err, operation)
	}
	row, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[refundRow])
	if err != nil {
		return nil, errstack.Wrap(err, operation)
	}
	return row.toDomain(), nil
}
