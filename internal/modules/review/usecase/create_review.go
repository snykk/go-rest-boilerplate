package usecase

import (
	"context"

	"github.com/snykk/go-rest-boilerplate/internal/modules/review/domain"
)

// CreateReviewInput is a review as its author sends it.
type CreateReviewInput struct {
	ProductID string
	AccountID string
	Rating    int
	Body      string
}

// CreateReview stores what the account says about a product it received, under the name the account has now. It returns
// domain.ErrProductNotFound for an unknown product, domain.ErrInvalidRating and domain.ErrInvalidBody for a review that
// breaks a rule, domain.ErrNotAllowed when no order of the account with the product was delivered,
// domain.ErrReviewExists for a second review of the product, and the error of a port that fails.
func (u *ReviewUsecase) CreateReview(ctx context.Context, input CreateReviewInput) (ReviewView, error) {
	if err := u.checkProduct(ctx, input.ProductID); err != nil {
		return ReviewView{}, err
	}
	author, err := u.deps.Accounts.Name(ctx, input.AccountID)
	if err != nil {
		return ReviewView{}, err
	}
	review, err := domain.NewReview(domain.Draft{
		ID:        u.deps.IDs.NewID(),
		ProductID: input.ProductID,
		AccountID: input.AccountID,
		Author:    author,
		Rating:    input.Rating,
		Body:      input.Body,
	}, u.deps.Clock.Now())
	if err != nil {
		return ReviewView{}, err
	}

	received, err := u.deps.Orders.HasDelivered(ctx, input.AccountID, input.ProductID)
	if err != nil {
		return ReviewView{}, err
	}
	if !received {
		return ReviewView{}, domain.ErrNotAllowed
	}
	if err := u.deps.Reviews.Create(ctx, review); err != nil {
		return ReviewView{}, err
	}
	return viewOf(review), nil
}
