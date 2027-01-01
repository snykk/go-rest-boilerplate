// Package rest serves the review use cases as a JSON API, with RFC 9457 problems for errors.
package rest

import (
	"context"

	"github.com/snykk/go-rest-boilerplate/internal/modules/review/usecase"
)

//go:generate go tool mockgen -source=usecases.go -destination=usecases_mock_test.go -package=rest_test

// UseCases is what the handlers need from the review use cases; *usecase.ReviewUsecase satisfies it, and its methods
// name the domain errors each call returns.
type UseCases interface {
	// CreateReview stores what an account says about a product it received.
	CreateReview(ctx context.Context, input usecase.CreateReviewInput) (usecase.ReviewView, error)
	// ListReviews returns a page of a product's reviews.
	ListReviews(ctx context.Context, productID string, limit, offset int) (usecase.ReviewPage, error)
}

var _ UseCases = (*usecase.ReviewUsecase)(nil)
