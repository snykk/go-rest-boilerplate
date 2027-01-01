//go:build integration

package postgres_test

import (
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/gateway/postgres"
	"github.com/snykk/go-rest-boilerplate/internal/platform/id"
	"github.com/snykk/go-rest-boilerplate/internal/testenv"
	"github.com/snykk/go-rest-boilerplate/migrations"
)

var baseTime = time.Date(2026, 12, 28, 9, 0, 0, 0, time.UTC) // whole seconds: Postgres keeps microseconds

// reconcileAfter is how long after its creation the provider is asked about a payment.
const reconcileAfter = 2 * time.Minute

// newPool is a pool on a database of the test's own, migrated with the real migrations.
func newPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	return testenv.Postgres(t, migrations.FS)
}

// newPayment is a new payment of the account for the order, created at createdAt.
func newPayment(orderID, accountID string, createdAt time.Time) *domain.Payment {
	return domain.NewPayment(domain.Draft{
		ID:        id.New(),
		OrderID:   orderID,
		AccountID: accountID,
		Amount:    2250,
		Currency:  "USD",
	}, createdAt)
}

// addProcessing stores a payment that waits for the buyer under the intent and returns its ID.
func addProcessing(t *testing.T, repo *postgres.PaymentRepo, payment *domain.Payment, intentID string) string {
	t.Helper()
	paymentID := payment.Stored().ID
	if _, err := repo.Open(t.Context(), payment); err != nil {
		t.Fatalf("Open = %v, want nil", err)
	}
	_, err := repo.Update(t.Context(), paymentID, func(payment *domain.Payment) error {
		return payment.Process(intentID, "http://pay.test/"+intentID, payment.Stored().CreatedAt.Add(reconcileAfter))
	})
	if err != nil {
		t.Fatalf("Update = %v, want nil", err)
	}
	return paymentID
}

// decline is a change that fails a payment.
func decline(payment *domain.Payment) error { return payment.Fail("card_declined") }
