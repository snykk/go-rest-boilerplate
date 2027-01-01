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
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/usecase"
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

// List pages through one account's orders, or through everyone's, in one state or in any, newest first, each order with
// its own lines.
func TestOrderRepoList(t *testing.T) {
	repo := postgres.NewOrderRepo(newPool(t))
	accountID, otherID := id.New(), id.New()
	oldest := addOrder(t, repo, accountID, baseTime)
	others := addOrder(t, repo, otherID, baseTime.Add(time.Minute))
	newest := addOrder(t, repo, accountID, baseTime.Add(2*time.Minute))
	for _, paid := range []string{oldest, others} {
		if _, err := repo.Update(t.Context(), paid, payAt(baseTime)); err != nil {
			t.Fatalf("Update = %v, want nil", err)
		}
	}

	tCases := []struct {
		name      string
		query     usecase.OrderQuery
		want      []string
		wantTotal int
	}{
		{
			name:      "an account's orders",
			query:     usecase.OrderQuery{AccountID: accountID, Limit: 10},
			want:      []string{newest, oldest},
			wantTotal: 2,
		},
		{
			name:      "everyone's orders",
			query:     usecase.OrderQuery{Limit: 10},
			want:      []string{newest, others, oldest},
			wantTotal: 3,
		},
		{
			name:      "a page of everyone's",
			query:     usecase.OrderQuery{Limit: 1, Offset: 1},
			want:      []string{others},
			wantTotal: 3,
		},
		{
			name:      "everyone's paid orders",
			query:     usecase.OrderQuery{State: domain.StatePaid, Limit: 10},
			want:      []string{others, oldest},
			wantTotal: 2,
		},
		{
			name:      "a page of an account's paid orders",
			query:     usecase.OrderQuery{AccountID: accountID, State: domain.StatePaid, Limit: 1},
			want:      []string{oldest},
			wantTotal: 1,
		},
		{name: "a state no order is in", query: usecase.OrderQuery{State: domain.StateShipped, Limit: 10}},
		{
			name:      "a page past the end",
			query:     usecase.OrderQuery{AccountID: accountID, Limit: 10, Offset: 5},
			wantTotal: 2,
		},
		{name: "an account without orders", query: usecase.OrderQuery{AccountID: id.New(), Limit: 10}},
	}
	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			orders, total, err := repo.List(t.Context(), tc.query)
			if err != nil {
				t.Fatalf("List = %v, want nil", err)
			}

			var got []string
			for _, order := range orders {
				stored := order.Stored()
				got = append(got, stored.ID)
				if last := stored.History[len(stored.History)-1]; len(stored.Lines) != 2 || last.State != stored.State {
					t.Errorf("order %s = %d lines, %s with %s last in its history, want 2 lines and the same state",
						stored.ID, len(stored.Lines), stored.State, last.State)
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

// Update saves the payment of a paid order, and the tracking of a shipped one.
func TestOrderRepoUpdateFulfilled(t *testing.T) {
	repo := postgres.NewOrderRepo(newPool(t))
	orderID := addOrder(t, repo, id.New(), baseTime)
	ship := func(order *domain.Order) error { return order.Ship("JNE 0042", baseTime.Add(time.Hour)) }

	for _, change := range []func(order *domain.Order) error{payAt(baseTime.Add(time.Minute)), ship} {
		if _, err := repo.Update(t.Context(), orderID, change); err != nil {
			t.Fatalf("Update = %v, want nil", err)
		}
	}

	stored, err := repo.ByID(t.Context(), orderID)
	if err != nil {
		t.Fatalf("ByID = %v, want nil", err)
	}
	got := stored.Stored()
	if got.State != domain.StateShipped || got.PaymentID != "payment-1" || got.Tracking != "JNE 0042" ||
		len(got.History) != 3 {
		t.Errorf("order = %+v, want it paid by payment-1 and shipped as JNE 0042", got)
	}
}

// HasDelivered finds a product in the account's own orders, from their delivery on.
func TestOrderRepoHasDelivered(t *testing.T) {
	repo := postgres.NewOrderRepo(newPool(t))
	accountID := id.New()
	orderID := addOrder(t, repo, accountID, baseTime)
	order, err := repo.ByID(t.Context(), orderID)
	if err != nil {
		t.Fatalf("ByID = %v, want nil", err)
	}
	productID := order.Stored().Lines[1].ProductID
	has := func(accountID, productID string) bool {
		t.Helper()
		delivered, err := repo.HasDelivered(t.Context(), accountID, productID)
		if err != nil {
			t.Fatalf("HasDelivered = %v, want nil", err)
		}
		return delivered
	}

	for _, step := range []struct {
		name   string
		change func(order *domain.Order) error
		want   bool
	}{
		{name: "paid", change: payAt(baseTime)},
		{name: "shipped", change: func(order *domain.Order) error { return order.Ship("JNE 0042", baseTime) }},
		{name: "delivered", change: func(order *domain.Order) error { return order.Deliver(baseTime) }, want: true},
	} {
		if _, err := repo.Update(t.Context(), orderID, step.change); err != nil {
			t.Fatalf("Update = %v, want nil", err)
		}
		if got := has(accountID, productID); got != step.want {
			t.Errorf("a %s order: HasDelivered = %t, want %t", step.name, got, step.want)
		}
	}
	if has(id.New(), productID) || has(accountID, id.New()) {
		t.Error("HasDelivered = true for another account or another product, want false")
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
