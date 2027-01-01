package usecase_test

import (
	"errors"
	"reflect"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/review/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/review/usecase"
)

// ListReviews returns the product's page within the page bounds.
func TestListReviews(t *testing.T) {
	tCases := []struct {
		name       string
		limit      int
		offset     int
		wantLimit  int
		wantOffset int
	}{
		{name: "the default page", wantLimit: 2},
		{name: "a page asked for", limit: 3, offset: 6, wantLimit: 3, wantOffset: 6},
		{name: "a page over the maximum", limit: 50, offset: -1, wantLimit: 5},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			f.products.EXPECT().Exists(gomock.Any(), "mug").Return(true, nil)
			f.reviews.EXPECT().List(gomock.Any(), "mug", tc.wantLimit, tc.wantOffset).
				Return([]domain.Review{stored}, 7, nil)

			got, err := f.useCase.ListReviews(t.Context(), "mug", tc.limit, tc.offset)

			want := usecase.ReviewPage{
				Items:  []usecase.ReviewView{view},
				Total:  7,
				Limit:  tc.wantLimit,
				Offset: tc.wantOffset,
			}
			if err != nil || !reflect.DeepEqual(got, want) {
				t.Errorf("ListReviews = %+v, %v, want %+v", got, err, want)
			}
		})
	}
}

// ListReviews has nothing to list for an unknown product, and returns the error of a port that fails.
func TestListReviewsErrors(t *testing.T) {
	tCases := []struct {
		name string
		mock func(f *fixture)
		want error
	}{
		{
			name: "an unknown product",
			mock: func(f *fixture) { f.products.EXPECT().Exists(gomock.Any(), "mug").Return(false, nil) },
			want: domain.ErrProductNotFound,
		},
		{
			name: "a store failure",
			mock: func(f *fixture) {
				f.products.EXPECT().Exists(gomock.Any(), "mug").Return(true, nil)
				f.reviews.EXPECT().List(gomock.Any(), "mug", 2, 0).Return(nil, 0, errStoreDown)
			},
			want: errStoreDown,
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			tc.mock(f)

			if _, err := f.useCase.ListReviews(t.Context(), "mug", 0, 0); !errors.Is(err, tc.want) {
				t.Errorf("ListReviews = %v, want %v", err, tc.want)
			}
		})
	}
}
