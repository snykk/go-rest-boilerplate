//go:build integration

package postgres_test

import (
	"errors"
	"testing"

	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/gateway/postgres"
	"github.com/snykk/go-rest-boilerplate/internal/platform/id"
)

// Update saves a change of state with what it does to the voucher's uses, and nothing when the change is refused or the
// state stays. A payment after the release counts a use nobody held.
func TestHoldRepoUpdate(t *testing.T) {
	pool := newPool(t)
	repo := postgres.NewHoldRepo(pool)
	addVoucher(t, pool, "ONCE", 1, 1, baseTime)
	request := requestOf(id.New())
	hold(t, repo, "ONCE", request)
	errRefused := errors.New("refused")

	steps := []struct {
		name         string
		change       func(hold *domain.Hold) error
		wantErr      error
		wantHeld     int
		wantRedeemed int
	}{
		{name: "placed", change: always((*domain.Hold).MarkOrdered), wantHeld: 1},
		{
			name: "refused",
			change: func(hold *domain.Hold) error {
				hold.Cancel()
				return errRefused
			},
			wantErr:  errRefused,
			wantHeld: 1,
		},
		{name: "cancelled", change: always((*domain.Hold).Cancel)},
		{name: "cancelled again", change: always((*domain.Hold).Cancel)},
		{name: "paid after the release", change: always((*domain.Hold).Redeem), wantRedeemed: 1},
		{name: "paid again", change: always((*domain.Hold).Redeem), wantRedeemed: 1},
	}
	for _, step := range steps {
		if err := repo.Update(t.Context(), request.OrderID, step.change); !errors.Is(err, step.wantErr) {
			t.Errorf("%s: Update = %v, want %v", step.name, err, step.wantErr)
		}
		wantUse(t, pool, "ONCE", step.wantHeld, step.wantRedeemed)
	}

	if err := repo.Update(t.Context(), id.New(), always((*domain.Hold).Cancel)); !errors.Is(err, domain.ErrHoldNotFound) {
		t.Errorf("Update of an unknown order = %v, want %v", err, domain.ErrHoldNotFound)
	}
}

// A released use, and one returned after a refund, go back to the quota and to the account, which can hold the voucher
// again.
func TestHoldRepoUpdateFreesTheQuota(t *testing.T) {
	tCases := []struct {
		name    string
		changes []func(hold *domain.Hold) error
	}{
		{name: "released", changes: []func(hold *domain.Hold) error{always((*domain.Hold).Release)}},
		{
			name:    "returned",
			changes: []func(hold *domain.Hold) error{always((*domain.Hold).Redeem), (*domain.Hold).Return},
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			pool := newPool(t)
			repo := postgres.NewHoldRepo(pool)
			addVoucher(t, pool, "ONCE", 1, 1, baseTime)
			accountID := id.New()
			first := requestOf(accountID)
			hold(t, repo, "ONCE", first)

			for _, change := range tc.changes {
				if err := repo.Update(t.Context(), first.OrderID, change); err != nil {
					t.Fatalf("Update = %v, want nil", err)
				}
			}

			hold(t, repo, "ONCE", requestOf(accountID))
			wantUse(t, pool, "ONCE", 1, 0)
		})
	}
}
