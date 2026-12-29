// Package cache keeps the catalog reads that every visitor repeats in Redis, in front of the product repository.
package cache

import (
	"context"
	"log/slog"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/cache"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
)

// redisTimeout bounds each call to Redis, so a Redis that hangs costs a read this long before Postgres serves it.
const redisTimeout = 200 * time.Millisecond

// ProductRepo is a usecase.ProductRepository that serves ByID and the first page of each category from a cache, and
// passes every other call on to the repository it wraps. A write removes the entries it changes: the product's, and
// the first page of the category it is in and of the one it was in. An entry a read stores while a write commits can
// be the old one; it lasts at most the time to live. When Redis fails the call is served by the wrapped repository, and
// the failure is logged at WARN.
type ProductRepo struct {
	usecase.ProductRepository
	cache    *cache.Cache
	settings Settings
	log      *slog.Logger
}

// Settings are how a ProductRepo caches.
type Settings struct {
	// TTL is how long an entry lives.
	TTL time.Duration
	// PageSize is the page size of the first pages it keeps: the one a list gets when it asks for none.
	PageSize int
}

var _ usecase.ProductRepository = (*ProductRepo)(nil)

// NewProductRepo returns a ProductRepo over products that keeps its entries in store.
func NewProductRepo(
	products usecase.ProductRepository, store *cache.Cache, settings Settings, log *slog.Logger,
) *ProductRepo {
	return &ProductRepo{ProductRepository: products, cache: store, settings: settings, log: log}
}

// page is a page of products as the cache keeps it.
type page struct {
	Products []domain.ProductStored
	Total    int
}

// ByID returns the product with the given ID from the cache, or from the wrapped repository, storing it.
func (r *ProductRepo) ByID(ctx context.Context, id string) (*domain.Product, error) {
	stored, err := through(ctx, r, productKey(id), func() (domain.ProductStored, error) {
		product, err := r.ProductRepository.ByID(ctx, id)
		if err != nil {
			return domain.ProductStored{}, err
		}
		return product.Stored(), nil
	})
	if err != nil {
		return nil, err
	}
	return domain.RestoreProduct(stored), nil
}

// List returns the first page of a category from the cache, or from the wrapped repository, storing it. A query that
// filters by anything else, or asks for another sort, page or page size, goes to the wrapped repository.
func (r *ProductRepo) List(ctx context.Context, query usecase.ProductQuery) ([]domain.Product, int, error) {
	first := usecase.ProductQuery{
		CategoryID: query.CategoryID,
		Sort:       usecase.SortNewest,
		Limit:      r.settings.PageSize,
	}
	if query.CategoryID == "" || query != first {
		return r.ProductRepository.List(ctx, query)
	}

	found, err := through(ctx, r, categoryKey(query.CategoryID), func() (page, error) {
		products, total, err := r.ProductRepository.List(ctx, query)
		if err != nil {
			return page{}, err
		}
		stored := make([]domain.ProductStored, len(products))
		for i := range products {
			stored[i] = products[i].Stored()
		}
		return page{Products: stored, Total: total}, nil
	})
	if err != nil {
		return nil, 0, err
	}

	products := make([]domain.Product, len(found.Products))
	for i, stored := range found.Products {
		products[i] = *domain.RestoreProduct(stored)
	}
	return products, found.Total, nil
}

// Create stores product through the wrapped repository and removes the first page of its category.
func (r *ProductRepo) Create(ctx context.Context, product *domain.Product) error {
	if err := r.ProductRepository.Create(ctx, product); err != nil {
		return err
	}

	r.forget(ctx, categoryKey(product.Details().CategoryID))
	return nil
}

// Update changes the product through the wrapped repository and removes its entry and the first pages of the category
// it was in and of the one it is in now.
func (r *ProductRepo) Update(
	ctx context.Context, id string, change func(product *domain.Product) error,
) (*domain.Product, error) {
	var before string
	product, err := r.ProductRepository.Update(ctx, id, func(product *domain.Product) error {
		before = product.Details().CategoryID
		return change(product)
	})
	if err != nil {
		return nil, err
	}

	r.forget(ctx, productKey(product.ID()), categoryKey(before), categoryKey(product.Details().CategoryID))
	return product, nil
}

// through returns the entry under key, or what load returns, which it stores unless load failed.
func through[V any](ctx context.Context, r *ProductRepo, key string, load func() (V, error)) (V, error) {
	var value V
	lookup, cancelLookup := context.WithTimeout(ctx, redisTimeout)
	defer cancelLookup()
	found, err := r.cache.Get(lookup, key, &value)
	if err != nil {
		r.warn(ctx, "read", err)
	}
	if found {
		return value, nil
	}

	value, err = load()
	if err != nil {
		return value, err
	}

	store, cancelStore := context.WithTimeout(ctx, redisTimeout)
	defer cancelStore()
	if err := r.cache.Set(store, key, value, r.settings.TTL); err != nil {
		r.warn(ctx, "write", err)
	}
	return value, nil
}

// forget removes the entries under keys, also when the request has ended: the write they belong to is done.
func (r *ProductRepo) forget(ctx context.Context, keys ...string) {
	remove, cancel := context.WithTimeout(context.WithoutCancel(ctx), redisTimeout)
	defer cancel()
	if err := r.cache.Delete(remove, keys...); err != nil {
		r.warn(ctx, "delete", err)
	}
}

func (r *ProductRepo) warn(ctx context.Context, operation string, err error) {
	attrs := []slog.Attr{slog.String("operation", operation), slog.String("error", err.Error())}
	if frames := errstack.Frames(err); frames != nil {
		attrs = append(attrs, slog.Any("error_stack", frames))
	}
	r.log.LogAttrs(ctx, slog.LevelWarn, "catalog cache failed", attrs...)
}

func productKey(id string) string { return "product:" + id }

func categoryKey(id string) string { return "category:" + id }
