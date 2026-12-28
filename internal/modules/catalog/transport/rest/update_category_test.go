package rest_test

import (
	"net/http"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/usecase"
)

// PUT /categories/{id} replaces a category, and answers 404 for an ID of none.
func TestHandlerUpdateCategory(t *testing.T) {
	updating := func(view usecase.CategoryView, err error) func(f *fixture) {
		return func(f *fixture) {
			f.categories.EXPECT().
				UpdateCategory(gomock.Any(), categoryID, usecase.CategoryInput{Name: "Mugs", ParentID: parentID}).
				Return(view, err)
		}
	}
	checkExchanges(t, http.MethodPut, []exchange{
		{
			name:   "a category is replaced",
			target: "/v1/categories/" + categoryID,
			body:   categoryBody,
			mock:   updating(categoryFixture(), nil),
			want:   outcome{status: 200, body: categoryJSON},
		},
		{
			name:   "an unknown category is not found",
			target: "/v1/categories/" + categoryID,
			body:   categoryBody,
			mock:   updating(usecase.CategoryView{}, domain.ErrCategoryNotFound),
			want:   outcome{status: 404, code: "not_found"},
		},
		{
			name:   "a parent that is not a UUID is refused before the use case is called",
			target: "/v1/categories/" + categoryID,
			body:   `{"name":"Mugs","parent_id":"kitchen"}`,
			want:   outcome{status: 422, code: "validation_failed", field: "parent_id"},
		},
		{
			name:   "an ID that is not a UUID is not found",
			target: "/v1/categories/mugs",
			body:   categoryBody,
			want:   outcome{status: 404, code: "not_found"},
		},
	})
}
