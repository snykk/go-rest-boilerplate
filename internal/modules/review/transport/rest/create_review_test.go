package rest_test

import (
	"net/http"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/review/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/review/usecase"
)

// POST /products/{id}/reviews stores the caller's review, and says why it refuses one.
func TestHandlerCreateReview(t *testing.T) {
	const body = `{"rating":5,"body":"Holds tea."}`
	returns := func(rating int, view usecase.ReviewView, err error) func(f *fixture) {
		return func(f *fixture) {
			f.useCases.EXPECT().CreateReview(gomock.Any(), usecase.CreateReviewInput{
				ProductID: productID,
				AccountID: accountID,
				Rating:    rating,
				Body:      "Holds tea.",
			}).Return(view, err)
		}
	}
	checkExchanges(t, http.MethodPost, []exchange{
		{
			name:   "a review",
			target: target,
			body:   body,
			mock:   returns(5, viewFixture(), nil),
			want:   outcome{status: http.StatusCreated, body: reviewJSON},
		},
		{
			name:   "a rating out of range",
			target: target,
			body:   `{"rating":6,"body":"Holds tea."}`,
			mock:   returns(6, usecase.ReviewView{}, domain.ErrInvalidRating),
			want:   outcome{status: http.StatusUnprocessableEntity, code: "validation_failed", field: "rating"},
		},
		{
			name:   "no rating",
			target: target,
			body:   `{"body":"Holds tea."}`,
			want:   outcome{status: http.StatusUnprocessableEntity, code: "validation_failed", field: "rating"},
		},
		{
			name:   "a text too long",
			target: target,
			body:   body,
			mock:   returns(5, usecase.ReviewView{}, domain.ErrInvalidBody),
			want:   outcome{status: http.StatusUnprocessableEntity, code: "validation_failed", field: "body"},
		},
		{
			name:   "a body that is not JSON",
			target: target,
			body:   `{`,
			want:   outcome{status: http.StatusBadRequest, code: "malformed_json"},
		},
		{
			name:   "a product never received",
			target: target,
			body:   body,
			mock:   returns(5, usecase.ReviewView{}, domain.ErrNotAllowed),
			want:   outcome{status: http.StatusForbidden, code: "review_not_allowed"},
		},
		{
			name:   "a second review",
			target: target,
			body:   body,
			mock:   returns(5, usecase.ReviewView{}, domain.ErrReviewExists),
			want:   outcome{status: http.StatusConflict, code: "review_exists"},
		},
		{
			name:   "an unknown product",
			target: target,
			body:   body,
			mock:   returns(5, usecase.ReviewView{}, domain.ErrProductNotFound),
			want:   outcome{status: http.StatusNotFound, code: "not_found"},
		},
		{
			name:   "an ID that is not a UUID",
			target: "/v1/products/mug/reviews",
			body:   body,
			want:   outcome{status: http.StatusNotFound, code: "not_found"},
		},
		{
			name:   "no caller",
			target: openTarget,
			body:   body,
			want:   outcome{status: http.StatusUnauthorized, code: "unauthenticated"},
		},
		{
			name:   "a store failure",
			target: target,
			body:   body,
			mock:   returns(5, usecase.ReviewView{}, errStoreDown),
			want:   outcome{status: http.StatusInternalServerError, code: "internal", logged: "10.0.0.1"},
		},
	})
}
