package rest_test

import (
	"net/http"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/domain"
)

// DELETE /categories/{id} removes a category, and answers 409 for one that still holds something.
func TestHandlerDeleteCategory(t *testing.T) {
	deleting := func(err error) func(f *fixture) {
		return func(f *fixture) { f.categories.EXPECT().DeleteCategory(gomock.Any(), categoryID).Return(err) }
	}
	checkExchanges(t, http.MethodDelete, []exchange{
		{
			name:   "an empty category is deleted",
			target: "/v1/categories/" + categoryID,
			mock:   deleting(nil),
			want:   outcome{status: 204},
		},
		{
			name:   "a category that holds something is a conflict",
			target: "/v1/categories/" + categoryID,
			mock:   deleting(domain.ErrCategoryNotEmpty),
			want:   outcome{status: 409, code: "category_not_empty"},
		},
		{
			name:   "an unknown category is not found",
			target: "/v1/categories/" + categoryID,
			mock:   deleting(domain.ErrCategoryNotFound),
			want:   outcome{status: 404, code: "not_found"},
		},
		{
			name:   "an ID that is not a UUID is not found",
			target: "/v1/categories/mugs",
			want:   outcome{status: 404, code: "not_found"},
		},
	})
}
