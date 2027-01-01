package rest_test

import (
	"net/http"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/review/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/review/usecase"
)

// GET /products/{id}/reviews returns a page of the product's reviews to anyone, as an empty list when it has none.
func TestHandlerListReviews(t *testing.T) {
	returns := func(limit, offset int, page usecase.ReviewPage, err error) func(f *fixture) {
		return func(f *fixture) {
			f.useCases.EXPECT().ListReviews(gomock.Any(), productID, limit, offset).Return(page, err)
		}
	}
	checkExchanges(t, http.MethodGet, []exchange{
		{
			name:   "the first page",
			target: openTarget,
			mock: returns(0, 0, usecase.ReviewPage{
				Items: []usecase.ReviewView{viewFixture()},
				Total: 1,
				Limit: 20,
			}, nil),
			want: outcome{status: http.StatusOK, body: `{"items":[` + reviewJSON + `],"total":1,"limit":20,"offset":0}`},
		},
		{
			name:   "a page that holds nothing",
			target: openTarget + "?limit=5&offset=10",
			mock:   returns(5, 10, usecase.ReviewPage{Total: 1, Limit: 5, Offset: 10}, nil),
			want:   outcome{status: http.StatusOK, body: `{"items":[],"total":1,"limit":5,"offset":10}`},
		},
		{
			name:   "a limit that is not a number",
			target: openTarget + "?limit=all",
			want:   outcome{status: http.StatusBadRequest, code: "invalid_query"},
		},
		{
			name:   "a negative offset",
			target: openTarget + "?offset=-1",
			want:   outcome{status: http.StatusBadRequest, code: "invalid_query"},
		},
		{
			name:   "an unknown product",
			target: openTarget,
			mock:   returns(0, 0, usecase.ReviewPage{}, domain.ErrProductNotFound),
			want:   outcome{status: http.StatusNotFound, code: "not_found"},
		},
		{
			name:   "a store failure",
			target: openTarget,
			mock:   returns(0, 0, usecase.ReviewPage{}, errStoreDown),
			want:   outcome{status: http.StatusInternalServerError, code: "internal", logged: "10.0.0.1"},
		},
	})
}
