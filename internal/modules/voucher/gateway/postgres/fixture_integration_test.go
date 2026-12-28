//go:build integration

package postgres_test

import (
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/gateway/postgres"
	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/usecase"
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

// addVoucher stores a voucher of 1000 off for a day from baseTime, with quota uses and perAccount of them per account,
// created at createdAt, and returns it.
func addVoucher(
	t *testing.T, pool *pgxpool.Pool, code string, quota, perAccount int, createdAt time.Time,
) *domain.Voucher {
	t.Helper()
	voucher, err := domain.NewVoucher(id.New(), domain.Terms{
		Code:        code,
		Kind:        domain.KindFixed,
		Value:       1000,
		MinSubtotal: 1,
		ValidFrom:   baseTime,
		ValidUntil:  baseTime.Add(24 * time.Hour),
		Quota:       quota,
		PerAccount:  perAccount,
	}, createdAt)
	if err != nil {
		t.Fatalf("NewVoucher = %v, want nil", err)
	}
	if err := postgres.NewVoucherRepo(pool).Create(t.Context(), voucher); err != nil {
		t.Fatalf("Create = %v, want nil", err)
	}
	return voucher
}

// requestOf is a new order of the account with a subtotal of 5000, whose hold expires at baseTime.
func requestOf(accountID string) domain.HoldRequest {
	return domain.HoldRequest{OrderID: id.New(), AccountID: accountID, Subtotal: 5000, ExpiresAt: baseTime}
}

// makeHold makes the hold of request as the use case does, at baseTime.
func makeHold(request domain.HoldRequest) usecase.MakeHold {
	return func(voucher *domain.Voucher, accountUses int) (*domain.Hold, error) {
		return voucher.Hold(request, accountUses, baseTime)
	}
}

// hold stores a hold of the voucher with the code for request, and fails the test when it is refused.
func hold(t *testing.T, repo *postgres.HoldRepo, code string, request domain.HoldRequest) {
	t.Helper()
	if _, err := repo.Create(t.Context(), code, request.OrderID, request.AccountID, makeHold(request)); err != nil {
		t.Fatalf("Create = %v, want nil", err)
	}
}

// always is change as an update that never fails.
func always(change func(hold *domain.Hold)) func(hold *domain.Hold) error {
	return func(hold *domain.Hold) error {
		change(hold)
		return nil
	}
}

// wantUse fails the test unless the voucher with the code counts held and redeemed uses.
func wantUse(t *testing.T, pool *pgxpool.Pool, code string, held, redeemed int) {
	t.Helper()
	voucher, err := postgres.NewVoucherRepo(pool).ByCode(t.Context(), code)
	if err != nil {
		t.Fatalf("ByCode = %v, want nil", err)
	}
	if want := (domain.Use{Held: held, Redeemed: redeemed}); voucher.Use() != want {
		t.Errorf("use of %s = %+v, want %+v", code, voucher.Use(), want)
	}
}
