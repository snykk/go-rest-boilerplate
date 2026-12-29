//go:build integration

package postgres_test

import (
	"errors"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/gateway/postgres"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
	"github.com/snykk/go-rest-boilerplate/internal/platform/id"
)

// ProductRepo gives a product back as it was stored, active or not, and tells an ID of none, or one that is not a
// UUID, apart from a failure.
func TestProductRepo(t *testing.T) {
	pool := newPool(t)
	repo := postgres.NewProductRepo(pool)
	kitchen := storeCategory(t, pool, "Kitchen", "")
	mug := storeProduct(t, pool, newProduct("MUG-01", "Mug", kitchen, 1250, 0))
	retired := storeProduct(t, pool, newProduct("MUG-00", "Old mug", kitchen, 900, 0))
	if _, err := repo.Update(t.Context(), retired.ID(), deactivate); err != nil {
		t.Fatalf("Update = %v, want nil", err)
	}

	if got, err := repo.ByID(t.Context(), mug.ID()); err != nil || !reflect.DeepEqual(got, mug) {
		t.Errorf("ByID = %+v, %v, want %+v", got, err, mug)
	}
	if got, err := repo.ByID(t.Context(), retired.ID()); err != nil || got.Active() {
		t.Errorf("ByID of a deactivated product = %+v, %v, want it, not active", got, err)
	}
	ids := []string{mug.ID(), retired.ID(), id.New(), "not-a-uuid"}
	if got, err := repo.ActiveByIDs(t.Context(), ids); err != nil || !reflect.DeepEqual(got, []domain.Product{*mug}) {
		t.Errorf("ActiveByIDs = %+v, %v, want the active one", got, err)
	}
	for _, productID := range []string{mug.ID(), retired.ID()} {
		if exists, err := repo.Exists(t.Context(), productID); err != nil || !exists {
			t.Errorf("Exists(%s) = %t, %v, want true", productID, exists, err)
		}
	}
	for _, productID := range []string{id.New(), "not-a-uuid"} {
		if _, err := repo.ByID(t.Context(), productID); !errors.Is(err, domain.ErrProductNotFound) {
			t.Errorf("ByID(%s) = %v, want %v", productID, err, domain.ErrProductNotFound)
		}
		if _, err := repo.Update(t.Context(), productID, deactivate); !errors.Is(err, domain.ErrProductNotFound) {
			t.Errorf("Update(%s) = %v, want %v", productID, err, domain.ErrProductNotFound)
		}
		if exists, err := repo.Exists(t.Context(), productID); err != nil || exists {
			t.Errorf("Exists(%s) = %t, %v, want false", productID, exists, err)
		}
	}
}

// Create and Update refuse a SKU another product has and a category that does not exist, with domain errors that
// carry no stack.
func TestProductRepoConflicts(t *testing.T) {
	pool := newPool(t)
	repo := postgres.NewProductRepo(pool)
	kitchen := storeCategory(t, pool, "Kitchen", "")
	storeProduct(t, pool, newProduct("MUG-01", "Mug", kitchen, 1250, 0))
	plate := storeProduct(t, pool, newProduct("PLATE-01", "Plate", kitchen, 2000, 0))
	tCases := []struct {
		name       string
		sku        string
		categoryID string
		wantErr    error
	}{
		{name: "a SKU in use", sku: "MUG-01", categoryID: kitchen, wantErr: domain.ErrSKUTaken},
		{name: "an unknown category", sku: "BOWL-01", categoryID: id.New(), wantErr: domain.ErrUnknownCategory},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			created := repo.Create(t.Context(), newProduct(tc.sku, "Bowl", tc.categoryID, 100, 0))
			_, updated := repo.Update(t.Context(), plate.ID(), func(product *domain.Product) error {
				details := product.Details()
				details.SKU, details.CategoryID = tc.sku, tc.categoryID
				return product.Change(details, baseTime)
			})

			for call, err := range map[string]error{"Create": created, "Update": updated} {
				if !errors.Is(err, tc.wantErr) || errstack.Frames(err) != nil {
					t.Errorf("%s = %v with stack %v, want %v without one", call, err, errstack.Frames(err), tc.wantErr)
				}
			}
		})
	}
}

// Update saves the change made to a product and nothing when the change is refused, and updates of one product at
// the same time apply one after the other, so none is lost.
func TestProductRepoUpdate(t *testing.T) {
	const updates = 8
	pool := newPool(t)
	repo := postgres.NewProductRepo(pool)
	mug := storeProduct(t, pool, newProduct("MUG-01", "Mug", storeCategory(t, pool, "Kitchen", ""), 1250, 0))
	raise := func(product *domain.Product) error {
		details := product.Details()
		details.Price++
		return product.Change(details, baseTime.Add(time.Minute))
	}

	failures := make([]error, updates)
	var updating sync.WaitGroup
	for i := range updates {
		updating.Go(func() { _, failures[i] = repo.Update(t.Context(), mug.ID(), raise) })
	}
	updating.Wait()
	if err := errors.Join(failures...); err != nil {
		t.Fatalf("Update = %v, want nil", err)
	}
	_, err := repo.Update(t.Context(), mug.ID(), func(product *domain.Product) error {
		product.SetActive(false, baseTime)
		return domain.ErrInvalidPrice
	})
	if !errors.Is(err, domain.ErrInvalidPrice) {
		t.Errorf("Update with a refused change = %v, want %v", err, domain.ErrInvalidPrice)
	}

	want := mug.Stored()
	want.Details.Price, want.UpdatedAt = 1250+updates, baseTime.Add(time.Minute)
	if got, err := repo.ByID(t.Context(), mug.ID()); err != nil || got.Stored() != want {
		t.Errorf("ByID after the updates = %+v, %v, want %+v", got, err, want)
	}
}
