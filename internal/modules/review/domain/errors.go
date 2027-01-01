package domain

import "errors"

// Errors of the review rules. Their messages are written for API clients and are safe to return to them.
var (
	ErrInvalidRating   = errors.New("the rating must be 1 to 5")
	ErrInvalidBody     = errors.New("the text must have 1 to 2000 characters")
	ErrProductNotFound = errors.New("product not found")
	ErrNotAllowed      = errors.New("only a customer who received the product can review it")
	ErrReviewExists    = errors.New("the account has already reviewed this product")
)
