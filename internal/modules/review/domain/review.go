// Package domain holds what customers say about the products they received, and the rules a review keeps, whatever
// stores or serves it.
package domain

import (
	"strings"
	"time"
	"unicode/utf8"
)

const (
	minRating = 1
	maxRating = 5
	// maxBody is the most characters the text of a review has.
	maxBody = 2000
)

// Draft is what a review is made of. Author is the name of the account as it is shown.
type Draft struct {
	ID        string
	ProductID string
	AccountID string
	Author    string
	Rating    int
	Body      string
}

// Review is what one customer says about one product. It never changes once it exists, and keeps the author's name as
// it was then.
type Review struct {
	ID        string
	ProductID string
	AccountID string
	Author    string
	Rating    int
	Body      string
	CreatedAt time.Time
}

// NewReview returns the review of draft written at now, without the spaces around its text. It returns ErrInvalidRating
// for a rating outside 1 to 5, and ErrInvalidBody for a text without 1 to 2000 characters.
func NewReview(draft Draft, now time.Time) (*Review, error) {
	if draft.Rating < minRating || draft.Rating > maxRating {
		return nil, ErrInvalidRating
	}
	body := strings.TrimSpace(draft.Body)
	if body == "" || utf8.RuneCountInString(body) > maxBody {
		return nil, ErrInvalidBody
	}
	return &Review{
		ID:        draft.ID,
		ProductID: draft.ProductID,
		AccountID: draft.AccountID,
		Author:    draft.Author,
		Rating:    draft.Rating,
		Body:      body,
		CreatedAt: now,
	}, nil
}
