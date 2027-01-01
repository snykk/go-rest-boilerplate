package usecase

import (
	"context"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/modules/review/domain"
)

// ReviewView is a review as the use cases return it, for anyone to read: it names its author but not their account.
type ReviewView struct {
	ID        string
	ProductID string
	Author    string
	Rating    int
	Body      string
	CreatedAt time.Time
}

// ReviewDeps are the ports and the settings a ReviewUsecase works with.
type ReviewDeps struct {
	Reviews  ReviewRepository
	Products Products
	Orders   Orders
	Accounts Accounts
	Clock    Clock
	IDs      IDGenerator
	PageSize PageSize
}

// PageSize bounds the number of reviews a list returns.
type PageSize struct {
	// Default is used when a list asks for no page size.
	Default int
	// Max is the most reviews a list returns.
	Max int
}

// ReviewUsecase runs the use cases on reviews. It is safe for concurrent use when its ports are.
type ReviewUsecase struct {
	deps ReviewDeps
}

// NewReviewUsecase returns a ReviewUsecase working with deps.
func NewReviewUsecase(deps ReviewDeps) *ReviewUsecase {
	return &ReviewUsecase{deps: deps}
}

func viewOf(review *domain.Review) ReviewView {
	return ReviewView{
		ID:        review.ID,
		ProductID: review.ProductID,
		Author:    review.Author,
		Rating:    review.Rating,
		Body:      review.Body,
		CreatedAt: review.CreatedAt,
	}
}

// checkProduct returns domain.ErrProductNotFound when the store has no product with the ID.
func (u *ReviewUsecase) checkProduct(ctx context.Context, productID string) error {
	exists, err := u.deps.Products.Exists(ctx, productID)
	if err != nil {
		return err
	}
	if !exists {
		return domain.ErrProductNotFound
	}
	return nil
}
