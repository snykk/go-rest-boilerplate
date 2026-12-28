//go:build integration

package postgres_test

import (
	"slices"
	"testing"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/gateway/postgres"
	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/usecase"
)

// List returns the active products that pass every filter of the query, in its order, a page at a time, with the
// number of all matches.
func TestProductRepoList(t *testing.T) {
	pool := newPool(t)
	repo := postgres.NewProductRepo(pool)
	kitchen, garden := storeCategory(t, pool, "Kitchen", ""), storeCategory(t, pool, "Garden", "")
	storeProduct(t, pool, newProduct("B", "blue mug", kitchen, 1250, time.Minute))
	storeProduct(t, pool, newProduct("A", "Amber mug", kitchen, 2000, 2*time.Minute))
	storeProduct(t, pool, newProduct("P", "Plate 100%", kitchen, 700, 3*time.Minute))
	storeProduct(t, pool, newProduct("S", "Spade", garden, 1250, 4*time.Minute))
	retired := storeProduct(t, pool, newProduct("R", "Retired mug", kitchen, 1000, 5*time.Minute))
	if _, err := repo.Update(t.Context(), retired.ID(), deactivate); err != nil {
		t.Fatalf("Update = %v, want nil", err)
	}
	tCases := []struct {
		name      string
		query     usecase.ProductQuery
		want      []string // the SKUs of the page, in order
		wantTotal int
	}{
		{name: "newest first", query: usecase.ProductQuery{Limit: 10}, want: []string{"S", "P", "A", "B"}, wantTotal: 4},
		{
			name:      "by name, in any case",
			query:     usecase.ProductQuery{Sort: usecase.SortName, Limit: 10},
			want:      []string{"A", "B", "P", "S"},
			wantTotal: 4,
		},
		{
			name:      "by price, the older ID first between equals",
			query:     usecase.ProductQuery{Sort: usecase.SortPrice, Limit: 10},
			want:      []string{"P", "B", "S", "A"},
			wantTotal: 4,
		},
		{
			name:      "one category",
			query:     usecase.ProductQuery{CategoryID: garden, Limit: 10},
			want:      []string{"S"},
			wantTotal: 1,
		},
		{
			name:      "between two prices, both included",
			query:     usecase.ProductQuery{MinPrice: 700, MaxPrice: 1250, Limit: 10},
			want:      []string{"S", "P", "B"},
			wantTotal: 3,
		},
		{
			name:      "part of a name, in any case",
			query:     usecase.ProductQuery{Text: "MUG", Limit: 10},
			want:      []string{"A", "B"},
			wantTotal: 2,
		},
		{
			name:      "a percent sign stands for itself",
			query:     usecase.ProductQuery{Text: "0%", Limit: 10},
			want:      []string{"P"},
			wantTotal: 1,
		},
		{
			name:      "a page past the first",
			query:     usecase.ProductQuery{Limit: 2, Offset: 2},
			want:      []string{"A", "B"},
			wantTotal: 4,
		},
		{name: "no match", query: usecase.ProductQuery{Text: "sofa", Limit: 10}},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			products, total, err := repo.List(t.Context(), tc.query)
			if err != nil {
				t.Fatalf("List = %v, want nil", err)
			}

			var got []string
			for i := range products {
				got = append(got, products[i].Details().SKU)
			}
			if !slices.Equal(got, tc.want) || total != tc.wantTotal {
				t.Errorf("List = %v of %d, want %v of %d", got, total, tc.want, tc.wantTotal)
			}
		})
	}
}
