//go:build integration

package cache_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	goredis "github.com/redis/go-redis/v9"

	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/domain"
	catalogcache "github.com/snykk/go-rest-boilerplate/internal/modules/catalog/gateway/cache"
	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/cache"
	"github.com/snykk/go-rest-boilerplate/internal/testenv"
)

const pageSize = 20

// memoryProducts is a repository that holds products in memory and counts the reads that reach it. The methods it
// does not have panic.
type memoryProducts struct {
	usecase.ProductRepository
	products map[string]domain.ProductStored
	reads    int
}

func (m *memoryProducts) ByID(_ context.Context, id string) (*domain.Product, error) {
	m.reads++
	stored, ok := m.products[id]
	if !ok {
		return nil, domain.ErrProductNotFound
	}
	return domain.RestoreProduct(stored), nil
}

func (m *memoryProducts) List(_ context.Context, query usecase.ProductQuery) ([]domain.Product, int, error) {
	m.reads++
	var products []domain.Product
	for _, stored := range m.products {
		if stored.Details.CategoryID == query.CategoryID {
			products = append(products, *domain.RestoreProduct(stored))
		}
	}
	return products, len(products), nil
}

func (m *memoryProducts) Create(_ context.Context, product *domain.Product) error {
	m.products[product.ID()] = product.Stored()
	return nil
}

func (m *memoryProducts) Update(
	_ context.Context, id string, change func(product *domain.Product) error,
) (*domain.Product, error) {
	product := domain.RestoreProduct(m.products[id])
	if err := change(product); err != nil {
		return nil, err
	}
	m.products[id] = product.Stored()
	return product, nil
}

// fixture is a ProductRepo that caches in a Redis database of its own for a minute, over a repository that holds the
// mug "mug-1" in the category "kitchen". It logs into logs.
type fixture struct {
	redis    *goredis.Client
	products *memoryProducts
	logs     *bytes.Buffer
	repo     *catalogcache.ProductRepo
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	mug := productFixture("mug-1", "kitchen", 1250).Stored()
	f := &fixture{
		redis:    testenv.Redis(t),
		products: &memoryProducts{products: map[string]domain.ProductStored{mug.ID: mug}},
		logs:     &bytes.Buffer{},
	}
	f.repo = catalogcache.NewProductRepo(f.products, cache.New(f.redis, "catalog"),
		catalogcache.Settings{TTL: time.Minute, PageSize: pageSize}, slog.New(slog.NewJSONHandler(f.logs, nil)))
	return f
}

func productFixture(id, categoryID string, price int64) *domain.Product {
	createdAt := time.Date(2026, 12, 28, 9, 0, 0, 0, time.UTC)
	return domain.RestoreProduct(domain.ProductStored{
		ID:        id,
		Details:   domain.ProductDetails{SKU: "MUG-01", Name: "Mug", CategoryID: categoryID, Price: price},
		Active:    true,
		CreatedAt: createdAt,
		UpdatedAt: createdAt,
	})
}

// firstPage is the query of a category's first page as a list with no parameters but the category asks for it.
func firstPage(categoryID string) usecase.ProductQuery {
	return usecase.ProductQuery{CategoryID: categoryID, Sort: usecase.SortNewest, Limit: pageSize}
}

// keys returns the keys Redis holds, in order.
func (f *fixture) keys(t *testing.T) []string {
	t.Helper()
	keys, err := f.redis.Keys(t.Context(), "*").Result()
	if err != nil {
		t.Fatalf("Keys = %v, want nil", err)
	}
	slices.Sort(keys)
	return keys
}

// A second read of a product and of a category's first page is served from Redis, equal to the first. A product that is
// not found is not cached.
func TestProductRepoReads(t *testing.T) {
	f := newFixture(t)
	want := productFixture("mug-1", "kitchen", 1250)

	for range 2 {
		if got, err := f.repo.ByID(t.Context(), "mug-1"); err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("ByID = %+v, %v, want %+v", got, err, want)
		}
		got, total, err := f.repo.List(t.Context(), firstPage("kitchen"))
		if err != nil || total != 1 || !reflect.DeepEqual(got, []domain.Product{*want}) {
			t.Errorf("List = %+v of %d, %v, want the mug of 1", got, total, err)
		}
	}
	if f.products.reads != 2 {
		t.Errorf("reads of the wrapped repository = %d, want 2", f.products.reads)
	}

	for range 2 {
		if _, err := f.repo.ByID(t.Context(), "mug-2"); !errors.Is(err, domain.ErrProductNotFound) {
			t.Errorf("ByID of an unknown product = %v, want %v", err, domain.ErrProductNotFound)
		}
	}
	if want := []string{"catalog:category:kitchen", "catalog:product:mug-1"}; !slices.Equal(f.keys(t), want) {
		t.Errorf("keys = %v, want %v", f.keys(t), want)
	}
	for _, key := range f.keys(t) {
		if ttl := f.redis.TTL(t.Context(), key).Val(); ttl <= 0 || ttl > time.Minute {
			t.Errorf("TTL(%s) = %v, want up to a minute", key, ttl)
		}
	}
}

// Every query but a category's first page, in the default order and size, is served by the wrapped repository and
// not cached.
func TestProductRepoListUncached(t *testing.T) {
	tCases := []struct {
		name   string
		change func(query *usecase.ProductQuery)
	}{
		{name: "every category", change: func(query *usecase.ProductQuery) { query.CategoryID = "" }},
		{name: "a price filter", change: func(query *usecase.ProductQuery) { query.MinPrice = 1 }},
		{name: "a search", change: func(query *usecase.ProductQuery) { query.Text = "mug" }},
		{name: "another sort", change: func(query *usecase.ProductQuery) { query.Sort = usecase.SortPrice }},
		{name: "another page", change: func(query *usecase.ProductQuery) { query.Offset = pageSize }},
		{name: "another page size", change: func(query *usecase.ProductQuery) { query.Limit = pageSize + 1 }},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			query := firstPage("kitchen")
			tc.change(&query)

			for range 2 {
				if _, _, err := f.repo.List(t.Context(), query); err != nil {
					t.Fatalf("List = %v, want nil", err)
				}
			}

			if f.products.reads != 2 || len(f.keys(t)) != 0 {
				t.Errorf("reads = %d, keys = %v, want 2 and none", f.products.reads, f.keys(t))
			}
		})
	}
}

// A write removes the entries it makes old, and only those: the product's, and the first page of each category it
// was or is in.
func TestProductRepoWrites(t *testing.T) {
	const product, kitchen, garden, bath = "catalog:product:mug-1", "catalog:category:kitchen",
		"catalog:category:garden", "catalog:category:bath"
	tCases := []struct {
		name  string
		write func(ctx context.Context, repo *catalogcache.ProductRepo) error
		want  []string // the keys left
	}{
		{
			name: "a new product",
			write: func(ctx context.Context, repo *catalogcache.ProductRepo) error {
				return repo.Create(ctx, productFixture("mug-2", "kitchen", 900))
			},
			want: []string{bath, garden, product},
		},
		{
			name: "a new price",
			write: func(ctx context.Context, repo *catalogcache.ProductRepo) error {
				_, err := repo.Update(ctx, "mug-1", func(product *domain.Product) error {
					details := product.Details()
					details.Price = 990
					return product.Change(details, product.UpdatedAt())
				})
				return err
			},
			want: []string{bath, garden},
		},
		{
			name: "a move to another category",
			write: func(ctx context.Context, repo *catalogcache.ProductRepo) error {
				_, err := repo.Update(ctx, "mug-1", func(product *domain.Product) error {
					details := product.Details()
					details.CategoryID = "garden"
					return product.Change(details, product.UpdatedAt())
				})
				return err
			},
			want: []string{bath},
		},
		{
			name: "a refused change",
			write: func(ctx context.Context, repo *catalogcache.ProductRepo) error {
				refuse := func(*domain.Product) error { return domain.ErrInvalidPrice }
				if _, err := repo.Update(ctx, "mug-1", refuse); !errors.Is(err, domain.ErrInvalidPrice) {
					return errors.New("the change was not refused")
				}
				return nil
			},
			want: []string{bath, garden, kitchen, product},
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			if _, err := f.repo.ByID(t.Context(), "mug-1"); err != nil {
				t.Fatalf("ByID = %v, want nil", err)
			}
			for _, categoryID := range []string{"kitchen", "garden", "bath"} {
				if _, _, err := f.repo.List(t.Context(), firstPage(categoryID)); err != nil {
					t.Fatalf("List(%s) = %v, want nil", categoryID, err)
				}
			}

			if err := tc.write(t.Context(), f.repo); err != nil {
				t.Fatalf("write = %v, want nil", err)
			}

			if got := f.keys(t); !slices.Equal(got, tc.want) {
				t.Errorf("keys = %v, want %v", got, tc.want)
			}
		})
	}
}

// With Redis down every read and write is served by the wrapped repository, and each failure is logged at WARN.
func TestProductRepoRedisDown(t *testing.T) {
	f := newFixture(t)
	if err := f.redis.Close(); err != nil {
		t.Fatalf("Close = %v, want nil", err)
	}

	if _, err := f.repo.ByID(t.Context(), "mug-1"); err != nil {
		t.Errorf("ByID = %v, want nil", err)
	}
	if _, _, err := f.repo.List(t.Context(), firstPage("kitchen")); err != nil {
		t.Errorf("List = %v, want nil", err)
	}
	if err := f.repo.Create(t.Context(), productFixture("mug-2", "kitchen", 900)); err != nil {
		t.Errorf("Create = %v, want nil", err)
	}

	for _, operation := range []string{"read", "write", "delete"} {
		if !strings.Contains(f.logs.String(), `"operation":"`+operation+`"`) {
			t.Errorf("logs = %s, want a failed %s", f.logs, operation)
		}
	}
	if warnings := strings.Count(f.logs.String(), `"level":"WARN"`); warnings != 5 {
		t.Errorf("warnings = %d, want 5; logs %s", warnings, f.logs)
	}
}
