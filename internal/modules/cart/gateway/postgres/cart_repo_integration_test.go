//go:build integration

package postgres_test

import (
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/snykk/go-rest-boilerplate/internal/modules/cart/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/cart/gateway/postgres"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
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

// set is the change that puts quantity units of the product in a cart at now.
func set(productID string, quantity int, now time.Time) func(cart *domain.Cart) error {
	return func(cart *domain.Cart) error { return cart.Set(productID, quantity, now) }
}

// wantLines fails the test unless the account's cart holds want.
func wantLines(t *testing.T, repo *postgres.CartRepo, accountID string, want ...domain.Line) {
	t.Helper()
	cart, err := repo.ByAccount(t.Context(), accountID)
	if err != nil {
		t.Fatalf("ByAccount = %v, want nil", err)
	}
	if got := cart.Lines(); !slices.Equal(got, want) {
		t.Errorf("Lines = %+v, want %+v", got, want)
	}
}

// Update saves the lines a change leaves, in the order they were added, and nothing when the change is refused. Carts
// of different accounts hold products of their own, and an account that added nothing has an empty cart.
func TestCartRepoUpdate(t *testing.T) {
	repo := postgres.NewCartRepo(newPool(t))
	accountID, otherID, mug, bowl := id.New(), id.New(), id.New(), id.New()
	oneMug := domain.Line{ProductID: mug, Quantity: 1, AddedAt: baseTime}
	threeMugs := domain.Line{ProductID: mug, Quantity: 3, AddedAt: baseTime}
	aBowl := domain.Line{ProductID: bowl, Quantity: 1, AddedAt: baseTime.Add(time.Minute)}
	wantLines(t, repo, accountID)

	for _, step := range []struct {
		name    string
		change  func(cart *domain.Cart) error
		wantErr error
		want    []domain.Line
	}{
		{name: "a first product", change: set(mug, 1, baseTime), want: []domain.Line{oneMug}},
		{name: "a second one", change: set(bowl, 1, aBowl.AddedAt), want: []domain.Line{oneMug, aBowl}},
		{
			name:   "another quantity",
			change: set(mug, 3, baseTime.Add(time.Hour)),
			want:   []domain.Line{threeMugs, aBowl},
		},
		{
			name:    "a refused quantity",
			change:  set(mug, 100, baseTime.Add(time.Hour)),
			wantErr: domain.ErrInvalidQuantity,
			want:    []domain.Line{threeMugs, aBowl},
		},
		{name: "a product removed", change: set(mug, 0, baseTime.Add(time.Hour)), want: []domain.Line{aBowl}},
	} {
		if _, err := repo.Update(t.Context(), accountID, step.change); !errors.Is(err, step.wantErr) {
			t.Errorf("%s: Update = %v, want %v", step.name, err, step.wantErr)
		}
		wantLines(t, repo, accountID, step.want...)
	}
	wantLines(t, repo, otherID)

	cart, err := repo.Update(t.Context(), accountID, func(cart *domain.Cart) error {
		cart.Clear(baseTime.Add(2 * time.Hour))
		return nil
	})
	if err != nil || len(cart.Lines()) != 0 {
		t.Errorf("Update = %+v, %v, want an empty cart", cart, err)
	}
	wantLines(t, repo, accountID)
	kept, err := repo.ByAccount(t.Context(), accountID)
	if err != nil {
		t.Fatalf("ByAccount = %v, want nil", err)
	}
	if got, want := kept.Stored().UpdatedAt, baseTime.Add(2*time.Hour); got != want {
		t.Errorf("UpdatedAt = %v, want %v", got, want)
	}
}

// Products added at the same time to a cart that does not exist yet are all in it, and no more than it can hold.
func TestCartRepoUpdateConcurrently(t *testing.T) {
	const products = 60
	repo := postgres.NewCartRepo(newPool(t))
	accountID := id.New()

	failures := make([]error, products)
	var adding sync.WaitGroup
	for i := range products {
		adding.Go(func() { _, failures[i] = repo.Update(t.Context(), accountID, set(id.New(), 1, baseTime)) })
	}
	adding.Wait()

	refused := 0
	for _, err := range failures {
		if errors.Is(err, domain.ErrCartFull) {
			refused++
		} else if err != nil {
			t.Errorf("Update = %v with stack %v, want nil or %v", err, errstack.Frames(err), domain.ErrCartFull)
		}
	}
	cart, err := repo.ByAccount(t.Context(), accountID)
	if err != nil {
		t.Fatalf("ByAccount = %v, want nil", err)
	}
	if lines := len(cart.Lines()); lines != 50 || refused != products-50 {
		t.Errorf("cart holds %d products and refused %d, want 50 and %d", lines, refused, products-50)
	}
}
