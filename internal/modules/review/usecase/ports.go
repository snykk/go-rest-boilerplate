// Package usecase runs the review use cases and declares the ports they need from the outside world.
package usecase

import (
	"context"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/modules/review/domain"
)

//go:generate go tool mockgen -source=ports.go -destination=ports_mock_test.go -package=usecase_test

// ReviewRepository stores reviews, at most one of each account for each product.
type ReviewRepository interface {
	// Create stores a new review, or returns domain.ErrReviewExists when its account has reviewed the product.
	Create(ctx context.Context, review *domain.Review) error
	// List returns the page of the product's reviews from offset, newest first and limit at most, and the number of
	// all.
	List(ctx context.Context, productID string, limit, offset int) (reviews []domain.Review, total int, err error)
}

// Products knows the products of the store.
type Products interface {
	// Exists reports whether a product, sold now or not, has the given ID.
	Exists(ctx context.Context, productID string) (bool, error)
}

// Orders knows what customers have ordered.
type Orders interface {
	// HasDelivered reports whether an order of the account with the product was delivered.
	HasDelivered(ctx context.Context, accountID, productID string) (bool, error)
}

// Accounts knows the customers.
type Accounts interface {
	// Name returns the name the account is shown by.
	Name(ctx context.Context, accountID string) (string, error)
}

// Clock tells the current time.
type Clock interface {
	Now() time.Time
}

// IDGenerator makes unique identifiers.
type IDGenerator interface {
	NewID() string
}
