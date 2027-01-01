package domain_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/modules/review/domain"
)

var baseTime = time.Date(2027, 1, 1, 9, 0, 0, 0, time.UTC)

// A review has a rating of 1 to 5 and a text of 1 to 2000 characters, which loses the spaces around it.
func TestNewReview(t *testing.T) {
	longest := strings.Repeat("é", 2000)
	tCases := []struct {
		name     string
		rating   int
		body     string
		want     error
		wantBody string
	}{
		{name: "the lowest rating", rating: 1, body: " Leaks.\n", wantBody: "Leaks."},
		{name: "the highest rating", rating: 5, body: "Holds tea.", wantBody: "Holds tea."},
		{name: "the longest text", rating: 3, body: longest, wantBody: longest},
		{name: "no rating", body: "Holds tea.", want: domain.ErrInvalidRating},
		{name: "a rating too high", rating: 6, body: "Holds tea.", want: domain.ErrInvalidRating},
		{name: "no text", rating: 3, want: domain.ErrInvalidBody},
		{name: "a blank text", rating: 3, body: " \n\t", want: domain.ErrInvalidBody},
		{name: "a text too long", rating: 3, body: longest + "é", want: domain.ErrInvalidBody},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			draft := domain.Draft{
				ID:        "review-1",
				ProductID: "mug",
				AccountID: "account-1",
				Author:    "Ada Lovelace",
				Rating:    tc.rating,
				Body:      tc.body,
			}

			got, err := domain.NewReview(draft, baseTime)

			if !errors.Is(err, tc.want) {
				t.Fatalf("NewReview = %v, want %v", err, tc.want)
			}
			if tc.want != nil {
				return
			}
			want := domain.Review{
				ID:        "review-1",
				ProductID: "mug",
				AccountID: "account-1",
				Author:    "Ada Lovelace",
				Rating:    tc.rating,
				Body:      tc.wantBody,
				CreatedAt: baseTime,
			}
			if *got != want {
				t.Errorf("NewReview = %+v, want %+v", *got, want)
			}
		})
	}
}
