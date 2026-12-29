//go:build integration

package postgres_test

import (
	"errors"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/gateway/postgres"
	"github.com/snykk/go-rest-boilerplate/internal/platform/id"
)

// An order reads back as it was stored, with its lines in their order; an unknown ID is domain.ErrOrderNotFound.
func TestOrderRepoCreate(t *testing.T) {
	repo := postgres.NewOrderRepo(newPool(t))
	order := newOrder(t, id.New(), baseTime)
	if err := repo.Create(t.Context(), order); err != nil {
		t.Fatalf("Create = %v, want nil", err)
	}

	got, err := repo.ByID(t.Context(), order.Stored().ID)
	if err != nil {
		t.Fatalf("ByID = %v, want nil", err)
	}
	if !reflect.DeepEqual(got.Stored(), order.Stored()) {
		t.Errorf("ByID = %+v, want %+v", got.Stored(), order.Stored())
	}

	if _, err := repo.ByID(t.Context(), id.New()); !errors.Is(err, domain.ErrOrderNotFound) {
		t.Errorf("ByID(unknown) = %v, want %v", err, domain.ErrOrderNotFound)
	}
}

// List pages through one account's orders, or through everyone's, newest first, each order with its own lines.
func TestOrderRepoList(t *testing.T) {
	repo := postgres.NewOrderRepo(newPool(t))
	accountID, otherID := id.New(), id.New()
	oldest := addOrder(t, repo, accountID, baseTime)
	others := addOrder(t, repo, otherID, baseTime.Add(time.Minute))
	newest := addOrder(t, repo, accountID, baseTime.Add(2*time.Minute))

	tCases := []struct {
		name      string
		account   string
		limit     int
		offset    int
		want      []string
		wantTotal int
	}{
		{name: "an account's orders", account: accountID, limit: 10, want: []string{newest, oldest}, wantTotal: 2},
		{name: "everyone's orders", limit: 10, want: []string{newest, others, oldest}, wantTotal: 3},
		{name: "a page of everyone's", limit: 1, offset: 1, want: []string{others}, wantTotal: 3},
		{name: "a page past the end", account: accountID, limit: 10, offset: 5, wantTotal: 2},
		{name: "an account without orders", account: id.New(), limit: 10},
	}
	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			orders, total, err := repo.List(t.Context(), tc.account, tc.limit, tc.offset)
			if err != nil {
				t.Fatalf("List = %v, want nil", err)
			}

			var got []string
			for _, order := range orders {
				stored := order.Stored()
				got = append(got, stored.ID)
				if len(stored.Lines) != 2 || len(stored.History) != 1 {
					t.Errorf("order %s = %d lines, %d history entries, want 2, 1",
						stored.ID, len(stored.Lines), len(stored.History))
				}
			}
			if !slices.Equal(got, tc.want) || total != tc.wantTotal {
				t.Errorf("List = %v of %d, want %v of %d", got, total, tc.want, tc.wantTotal)
			}
		})
	}
}

// Update saves the state and the new history of an order, and nothing when the change is refused.
func TestOrderRepoUpdate(t *testing.T) {
	repo := postgres.NewOrderRepo(newPool(t))
	orderID := addOrder(t, repo, id.New(), baseTime)
	cancelledAt := baseTime.Add(time.Minute)

	updated, err := repo.Update(t.Context(), orderID, cancelAt(cancelledAt))
	if err != nil {
		t.Fatalf("Update = %v, want nil", err)
	}
	want := []domain.HistoryEntry{
		{State: domain.StatePending, At: baseTime},
		{State: domain.StateCancelled, Note: "customer", At: cancelledAt},
	}
	stored, err := repo.ByID(t.Context(), orderID)
	if err != nil {
		t.Fatalf("ByID = %v, want nil", err)
	}
	if got := stored.Stored(); got.State != domain.StateCancelled || !slices.Equal(got.History, want) {
		t.Errorf("order = %s, history %+v, want cancelled, %+v", got.State, got.History, want)
	}
	if !reflect.DeepEqual(updated.Stored(), stored.Stored()) {
		t.Errorf("Update = %+v, want the stored order %+v", updated.Stored(), stored.Stored())
	}

	_, err = repo.Update(t.Context(), orderID, cancelAt(cancelledAt))
	if !errors.Is(err, domain.ErrInvalidTransition) {
		t.Errorf("Update again = %v, want %v", err, domain.ErrInvalidTransition)
	}
	if again, err := repo.ByID(t.Context(), orderID); err != nil || len(again.Stored().History) != 2 {
		t.Errorf("history after a refused change = %+v, %v, want 2 entries", again, err)
	}
	if _, err := repo.Update(t.Context(), id.New(), cancelAt(cancelledAt)); !errors.Is(err, domain.ErrOrderNotFound) {
		t.Errorf("Update(unknown) = %v, want %v", err, domain.ErrOrderNotFound)
	}
}

// Update saves the payment of a paid order.
func TestOrderRepoUpdatePaid(t *testing.T) {
	repo := postgres.NewOrderRepo(newPool(t))
	orderID, paymentID := addOrder(t, repo, id.New(), baseTime), id.New()

	_, err := repo.Update(t.Context(), orderID, func(order *domain.Order) error {
		order.Pay(paymentID, baseTime.Add(time.Minute))
		return nil
	})
	if err != nil {
		t.Fatalf("Update = %v, want nil", err)
	}

	stored, err := repo.ByID(t.Context(), orderID)
	if err != nil {
		t.Fatalf("ByID = %v, want nil", err)
	}
	if got := stored.Stored(); got.State != domain.StatePaid || got.PaymentID != paymentID || len(got.History) != 2 {
		t.Errorf("order = %+v, want it paid by %s", got, paymentID)
	}
}

// Of concurrent updates of one order, the row lock lets one cancel it and shows the others that it is cancelled.
func TestOrderRepoUpdateConcurrently(t *testing.T) {
	repo := postgres.NewOrderRepo(newPool(t))
	orderID := addOrder(t, repo, id.New(), baseTime)
	const updates = 10
	results := make(chan error, updates)

	for range updates {
		go func() {
			_, err := repo.Update(t.Context(), orderID, cancelAt(baseTime))
			results <- err
		}()
	}

	cancelled := 0
	for range updates {
		switch err := <-results; {
		case err == nil:
			cancelled++
		case !errors.Is(err, domain.ErrInvalidTransition):
			t.Errorf("Update = %v, want nil or %v", err, domain.ErrInvalidTransition)
		}
	}
	if cancelled != 1 {
		t.Errorf("updates that cancelled = %d, want 1", cancelled)
	}
}

// Expired lists the pending orders past their expiry, oldest first and no more than asked for.
func TestOrderRepoExpired(t *testing.T) {
	repo := postgres.NewOrderRepo(newPool(t))
	accountID, now := id.New(), baseTime.Add(15*time.Minute)
	due, overdue := addOrder(t, repo, accountID, baseTime), addOrder(t, repo, accountID, baseTime.Add(-time.Minute))
	addOrder(t, repo, accountID, baseTime.Add(time.Second))
	cancelled := addOrder(t, repo, accountID, baseTime.Add(-time.Hour))
	if _, err := repo.Update(t.Context(), cancelled, cancelAt(baseTime)); err != nil {
		t.Fatalf("Update = %v, want nil", err)
	}

	for limit, want := range map[int][]string{10: {overdue, due}, 1: {overdue}} {
		if got, err := repo.Expired(t.Context(), now, limit); err != nil || !slices.Equal(got, want) {
			t.Errorf("Expired(limit %d) = %v, %v, want %v", limit, got, err, want)
		}
	}
}
