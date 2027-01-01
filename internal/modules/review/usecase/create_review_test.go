package usecase_test

import (
	"errors"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/review/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/review/usecase"
)

// CreateReview stores the review of a customer who received the product, under the name of their account. It refuses,
// in this order, an unknown product, a review that breaks a rule, one of a product the customer never received and a
// second one.
func TestCreateReview(t *testing.T) {
	product := func(f *fixture) { f.products.EXPECT().Exists(gomock.Any(), "mug").Return(true, nil) }
	author := func(f *fixture) {
		product(f)
		f.accounts.EXPECT().Name(gomock.Any(), "account-1").Return("Ada Lovelace", nil)
	}
	received := func(delivered bool, err error) func(f *fixture) {
		return func(f *fixture) {
			author(f)
			f.orders.EXPECT().HasDelivered(gomock.Any(), "account-1", "mug").Return(delivered, err)
		}
	}
	created := func(err error) func(f *fixture) {
		return func(f *fixture) {
			received(true, nil)(f)
			f.reviews.EXPECT().Create(gomock.Any(), &stored).Return(err)
		}
	}
	tCases := []struct {
		name   string
		mock   func(f *fixture)
		rating int
		want   error
	}{
		{name: "a product that was received", mock: created(nil), rating: 5},
		{
			name: "an unknown product",
			mock: func(f *fixture) { f.products.EXPECT().Exists(gomock.Any(), "mug").Return(false, nil) },
			want: domain.ErrProductNotFound,
		},
		{
			name: "the catalog fails",
			mock: func(f *fixture) { f.products.EXPECT().Exists(gomock.Any(), "mug").Return(false, errStoreDown) },
			want: errStoreDown,
		},
		{
			name: "the accounts fail",
			mock: func(f *fixture) {
				product(f)
				f.accounts.EXPECT().Name(gomock.Any(), "account-1").Return("", errStoreDown)
			},
			want: errStoreDown,
		},
		{name: "a rating out of range", mock: author, rating: 6, want: domain.ErrInvalidRating},
		{
			name:   "a product never received",
			mock:   received(false, nil),
			rating: 5,
			want:   domain.ErrNotAllowed,
		},
		{name: "the orders fail", mock: received(false, errStoreDown), rating: 5, want: errStoreDown},
		{name: "a second review", mock: created(domain.ErrReviewExists), rating: 5, want: domain.ErrReviewExists},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			tc.mock(f)

			got, err := f.useCase.CreateReview(t.Context(), usecase.CreateReviewInput{
				ProductID: "mug",
				AccountID: "account-1",
				Rating:    tc.rating,
				Body:      "Holds tea. ",
			})

			if !errors.Is(err, tc.want) {
				t.Fatalf("CreateReview = %v, want %v", err, tc.want)
			}
			if tc.want == nil && got != view {
				t.Errorf("CreateReview = %+v, want %+v", got, view)
			}
		})
	}
}
