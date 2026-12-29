//go:build integration

package postgres_test

import (
	"errors"
	"sync"
	"testing"

	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/gateway/postgres"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
	"github.com/snykk/go-rest-boilerplate/internal/platform/id"
)

// Create counts a hold on its voucher. The same order again gets the hold it has, and a second order of the account is
// refused with nothing stored.
func TestHoldRepoCreate(t *testing.T) {
	pool := newPool(t)
	repo := postgres.NewHoldRepo(pool)
	voucher := addVoucher(t, pool, "ONCE", 5, 1, baseTime)
	accountID := id.New()
	first := requestOf(accountID)
	want := domain.HoldStored{
		OrderID:   first.OrderID,
		VoucherID: voucher.ID(),
		Code:      "ONCE",
		AccountID: accountID,
		Discount:  1000,
		State:     domain.StateHeld,
		ExpiresAt: baseTime,
	}

	for range 2 {
		stored, err := repo.Create(t.Context(), "ONCE", first.OrderID, accountID, makeHold(first))
		if err != nil {
			t.Fatalf("Create = %v, want nil", err)
		}
		if stored.Stored() != want {
			t.Errorf("Create = %+v, want %+v", stored.Stored(), want)
		}
		wantUse(t, pool, "ONCE", 1, 0)
	}

	second := requestOf(accountID)
	_, err := repo.Create(t.Context(), "ONCE", second.OrderID, accountID, makeHold(second))
	if !errors.Is(err, domain.ErrAccountLimit) || errstack.Frames(err) != nil {
		t.Errorf("Create for a second order = %v with stack %v, want %v without one",
			err, errstack.Frames(err), domain.ErrAccountLimit)
	}
	wantUse(t, pool, "ONCE", 1, 0)
	if uses, err := repo.AccountUses(t.Context(), voucher.ID(), accountID); err != nil || uses != 1 {
		t.Errorf("AccountUses = %d, %v, want 1", uses, err)
	}

	_, err = repo.Create(t.Context(), "UNKNOWN", second.OrderID, accountID, makeHold(second))
	if !errors.Is(err, domain.ErrVoucherNotFound) {
		t.Errorf("Create on an unknown code = %v, want %v", err, domain.ErrVoucherNotFound)
	}
}

// Of the orders of different accounts that hold a voucher at the same time, exactly as many get it as its quota has.
func TestHoldRepoCreateConcurrently(t *testing.T) {
	const orders, quota = 20, 3
	pool := newPool(t)
	repo := postgres.NewHoldRepo(pool)
	addVoucher(t, pool, "LAST3", quota, 1, baseTime)

	failures := make([]error, orders)
	var holding sync.WaitGroup
	for i := range orders {
		holding.Go(func() {
			request := requestOf(id.New())
			_, failures[i] = repo.Create(t.Context(), "LAST3", request.OrderID, request.AccountID, makeHold(request))
		})
	}
	holding.Wait()

	exhausted := 0
	for _, err := range failures {
		if errors.Is(err, domain.ErrExhausted) {
			exhausted++
		} else if err != nil {
			t.Errorf("Create = %v, want nil or %v", err, domain.ErrExhausted)
		}
	}
	if exhausted != orders-quota {
		t.Errorf("refused holds = %d, want %d", exhausted, orders-quota)
	}
	wantUse(t, pool, "LAST3", quota, 0)
}

// Of the orders one account places at the same time, exactly as many get the voucher as it allows an account.
func TestHoldRepoCreateConcurrentlyForAccount(t *testing.T) {
	const orders = 10
	pool := newPool(t)
	repo := postgres.NewHoldRepo(pool)
	addVoucher(t, pool, "ONCE", 100, 1, baseTime)
	accountID := id.New()

	failures := make([]error, orders)
	var holding sync.WaitGroup
	for i := range orders {
		holding.Go(func() {
			request := requestOf(accountID)
			_, failures[i] = repo.Create(t.Context(), "ONCE", request.OrderID, accountID, makeHold(request))
		})
	}
	holding.Wait()

	refused := 0
	for _, err := range failures {
		if errors.Is(err, domain.ErrAccountLimit) {
			refused++
		} else if err != nil {
			t.Errorf("Create = %v, want nil or %v", err, domain.ErrAccountLimit)
		}
	}
	if refused != orders-1 {
		t.Errorf("refused holds = %d, want %d", refused, orders-1)
	}
	wantUse(t, pool, "ONCE", 1, 0)
}
