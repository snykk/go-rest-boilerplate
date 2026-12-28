// Package postgres stores the payment module's payments, the provider's events it handled and the events that announce
// what became of the payments, in the PostgreSQL tables created by the payment migrations.
package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/database"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
)

// PaymentRepo stores payments in the payments table. IDs are UUIDs, and times are read back in UTC.
type PaymentRepo struct {
	db database.Querier
}

var _ usecase.PaymentRepository = (*PaymentRepo)(nil)

// NewPaymentRepo returns a PaymentRepo that runs its queries on querier.
func NewPaymentRepo(querier database.Querier) *PaymentRepo {
	return &PaymentRepo{db: querier}
}

// queryPayment returns the one payment query selects, or domain.ErrPaymentNotFound.
func queryPayment(
	ctx context.Context, querier database.Querier, operation, query string, args ...any,
) (*domain.Payment, error) {
	rows, err := querier.Query(ctx, query, args...)
	if err != nil {
		return nil, errstack.Wrap(err, operation)
	}
	row, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[paymentRow])
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrPaymentNotFound
	}
	if err != nil {
		return nil, errstack.Wrap(err, operation)
	}
	return row.toDomain(), nil
}
