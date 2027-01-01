//go:build integration

package postgres_test

import (
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/gateway/postgres"
	"github.com/snykk/go-rest-boilerplate/internal/platform/id"
	"github.com/snykk/go-rest-boilerplate/internal/testenv"
	"github.com/snykk/go-rest-boilerplate/migrations"
)

var baseTime = time.Date(2026, 12, 28, 9, 0, 0, 0, time.UTC) // whole seconds: Postgres keeps microseconds

// newPool is a pool on a database of the test's own, migrated with the real migrations.
func newPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	return testenv.Postgres(t, migrations.FS)
}

// newOrder is a new order of two mugs and a teapot of the account, placed at placedAt and expiring 15 minutes later.
func newOrder(t *testing.T, accountID string, placedAt time.Time) *domain.Order {
	t.Helper()
	order, err := domain.NewOrder(domain.Draft{
		ID:        id.New(),
		AccountID: accountID,
		Lines: []domain.Line{
			{ProductID: id.New(), Name: "Teapot", Quantity: 1, UnitPrice: 2500},
			{ProductID: id.New(), Name: "Mug", Quantity: 2, UnitPrice: 1250},
		},
		Currency:    "USD",
		VoucherCode: "WELCOME10",
		Discount:    500,
		Address: domain.Address{
			Recipient:  "Ada Lovelace",
			Phone:      "+44 20 7946 0000",
			Street:     "12 St James's Square",
			City:       "London",
			PostalCode: "SW1Y 4JH",
			Note:       "Leave it with the porter",
		},
		ExpiresAt: placedAt.Add(15 * time.Minute),
	}, placedAt)
	if err != nil {
		t.Fatalf("NewOrder = %v, want nil", err)
	}
	return order
}

// addOrder stores newOrder and returns its ID.
func addOrder(t *testing.T, repo *postgres.OrderRepo, accountID string, placedAt time.Time) string {
	t.Helper()
	order := newOrder(t, accountID, placedAt)
	if err := repo.Create(t.Context(), order); err != nil {
		t.Fatalf("Create = %v, want nil", err)
	}
	return order.Stored().ID
}

// cancelAt is a change that cancels an order at at, for the customer.
func cancelAt(at time.Time) func(order *domain.Order) error {
	return func(order *domain.Order) error { return order.Cancel("customer", at) }
}

// payAt is a change that pays an order with payment-1 at at.
func payAt(at time.Time) func(order *domain.Order) error {
	return func(order *domain.Order) error {
		order.Pay("payment-1", at)
		return nil
	}
}
