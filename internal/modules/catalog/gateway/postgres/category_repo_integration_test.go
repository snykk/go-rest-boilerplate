//go:build integration

package postgres_test

import (
	"errors"
	"reflect"
	"sync"
	"testing"

	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/gateway/postgres"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
	"github.com/snykk/go-rest-boilerplate/internal/platform/id"
)

// changeTo is a change that gives a category the name and the parent.
func changeTo(name, parentID string) func(category *domain.Category) error {
	return func(category *domain.Category) error { return category.Change(name, parentID) }
}

// CategoryRepo stores the tree of categories and lists it by name. It refuses a name in use under the same parent, in
// any case, a parent that is unknown or has a parent, a parent for a category with children, and the removal of a
// category that holds a product or a child.
func TestCategoryRepo(t *testing.T) {
	pool := newPool(t)
	repo := postgres.NewCategoryRepo(pool)
	kitchen := storeCategory(t, pool, "Kitchen", "")
	mugs := storeCategory(t, pool, "mugs", kitchen)
	garden := storeCategory(t, pool, "Garden", "")
	storeCategory(t, pool, "Mugs", garden)
	tools := storeCategory(t, pool, "Tools", garden)
	storeProduct(t, pool, newProduct("SPADE-01", "Spade", tools, 100, 0))

	refusals := []struct {
		name    string
		refused func() error
		wantErr error
	}{
		{
			name:    "create a name in use at the top",
			refused: func() error { return repo.Create(t.Context(), newCategory("KITCHEN", "")) },
			wantErr: domain.ErrCategoryNameTaken,
		},
		{
			name:    "create a name in use under the parent",
			refused: func() error { return repo.Create(t.Context(), newCategory("Mugs", kitchen)) },
			wantErr: domain.ErrCategoryNameTaken,
		},
		{
			name:    "create under a child",
			refused: func() error { return repo.Create(t.Context(), newCategory("Tea mugs", mugs)) },
			wantErr: domain.ErrInvalidParent,
		},
		{
			name:    "create under an unknown parent",
			refused: func() error { return repo.Create(t.Context(), newCategory("Mugs", id.New())) },
			wantErr: domain.ErrInvalidParent,
		},
		{
			name: "move a category with children under another",
			refused: func() error {
				_, err := repo.Update(t.Context(), garden, changeTo("Garden", kitchen))
				return err
			},
			wantErr: domain.ErrInvalidParent,
		},
		{
			name: "rename to a name in use",
			refused: func() error {
				_, err := repo.Update(t.Context(), garden, changeTo("kitchen", ""))
				return err
			},
			wantErr: domain.ErrCategoryNameTaken,
		},
		{
			name: "update an unknown category",
			refused: func() error {
				_, err := repo.Update(t.Context(), id.New(), changeTo("Bath", ""))
				return err
			},
			wantErr: domain.ErrCategoryNotFound,
		},
		{
			name:    "delete a category with a child",
			refused: func() error { return repo.Delete(t.Context(), kitchen) },
			wantErr: domain.ErrCategoryNotEmpty,
		},
		{
			name:    "delete a category with a product",
			refused: func() error { return repo.Delete(t.Context(), tools) },
			wantErr: domain.ErrCategoryNotEmpty,
		},
		{
			name:    "delete an unknown category",
			refused: func() error { return repo.Delete(t.Context(), "not-a-uuid") },
			wantErr: domain.ErrCategoryNotFound,
		},
	}
	for _, refusal := range refusals {
		if err := refusal.refused(); !errors.Is(err, refusal.wantErr) || errstack.Frames(err) != nil {
			t.Errorf("%s = %v with stack %v, want %v without one", refusal.name, err, errstack.Frames(err), refusal.wantErr)
		}
	}

	want := domain.CategoryStored{ID: mugs, Name: "Cups", ParentID: garden}
	if got, err := repo.Update(t.Context(), mugs, changeTo("Cups", garden)); err != nil || got.Stored() != want {
		t.Errorf("Update = %+v, %v, want %+v", got, err, want)
	}
	if err := repo.Delete(t.Context(), kitchen); err != nil {
		t.Errorf("Delete of an empty category = %v, want nil", err)
	}
	categories, err := repo.List(t.Context())
	if err != nil {
		t.Fatalf("List = %v, want nil", err)
	}
	var names []string
	for i := range categories {
		names = append(names, categories[i].Name())
	}
	if want := []string{"Cups", "Garden", "Mugs", "Tools"}; !reflect.DeepEqual(names, want) {
		t.Errorf("List = %v, want %v", names, want)
	}
}

// Of a category given a parent and a child added under it at the same time, one is refused, so the tree never grows
// a second level.
func TestCategoryRepoOneLevel(t *testing.T) {
	pool := newPool(t)
	repo := postgres.NewCategoryRepo(pool)
	kitchen := storeCategory(t, pool, "Kitchen", "")

	for range 10 {
		moved := storeCategory(t, pool, "Mugs", "")
		child := newCategory("Tea mugs", moved)
		var moveErr, childErr error
		var racing sync.WaitGroup
		racing.Go(func() { _, moveErr = repo.Update(t.Context(), moved, changeTo("Mugs", kitchen)) })
		racing.Go(func() { childErr = repo.Create(t.Context(), child) })
		racing.Wait()

		if (moveErr == nil) == (childErr == nil) {
			t.Fatalf("move = %v and child = %v, want exactly one refused", moveErr, childErr)
		}
		if err := errors.Join(moveErr, childErr); !errors.Is(err, domain.ErrInvalidParent) {
			t.Errorf("the refused one = %v, want %v", err, domain.ErrInvalidParent)
		}
		if childErr == nil {
			if err := repo.Delete(t.Context(), child.ID()); err != nil {
				t.Fatalf("Delete child = %v, want nil", err)
			}
		}
		if err := repo.Delete(t.Context(), moved); err != nil {
			t.Fatalf("Delete = %v, want nil", err)
		}
	}
}
