package rest

import (
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/modules/review/usecase"
)

// reviewResponse is a review as anyone may read it.
type reviewResponse struct {
	ID        string `json:"id" example:"0193f0a2-6c1e-7b3d-9a52-3f0f6a1d2c60"`
	ProductID string `json:"product_id" example:"0193f0a2-6c1e-7b3d-9a52-3f0f6a1d2c46"`
	// Author is the name of the customer when they wrote the review.
	Author    string    `json:"author" example:"Ada Lovelace"`
	Rating    int       `json:"rating" example:"5"`
	Body      string    `json:"body" example:"Keeps the tea warm."`
	CreatedAt time.Time `json:"created_at"`
} // @name Review

type reviewListResponse struct {
	Items []reviewResponse `json:"items"`
	// Total is the number of the product's reviews.
	Total  int `json:"total" example:"1"`
	Limit  int `json:"limit" example:"20"`
	Offset int `json:"offset" example:"0"`
} // @name ReviewList

func toReviewListResponse(page usecase.ReviewPage) reviewListResponse {
	items := make([]reviewResponse, len(page.Items))
	for i, view := range page.Items {
		items[i] = reviewResponse(view)
	}
	return reviewListResponse{Items: items, Total: page.Total, Limit: page.Limit, Offset: page.Offset}
}
