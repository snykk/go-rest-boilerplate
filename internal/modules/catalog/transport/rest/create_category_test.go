package rest_test

import (
	"net/http"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/usecase"
)

// POST /categories stores a category, at the top of the tree when the body names no parent.
func TestHandlerCreateCategory(t *testing.T) {
	creating := func(input usecase.CategoryInput, view usecase.CategoryView, err error) func(f *fixture) {
		return func(f *fixture) { f.categories.EXPECT().CreateCategory(gomock.Any(), input).Return(view, err) }
	}
	child := usecase.CategoryInput{Name: "Mugs", ParentID: parentID}
	checkExchanges(t, http.MethodPost, []exchange{
		{
			name:   "a category is created under its parent",
			target: "/v1/categories",
			body:   categoryBody,
			mock:   creating(child, categoryFixture(), nil),
			want:   outcome{status: 201, body: categoryJSON},
		},
		{
			name:   "a category with no parent is created at the top",
			target: "/v1/categories",
			body:   `{"name":"Kitchen"}`,
			mock: creating(usecase.CategoryInput{Name: "Kitchen"},
				usecase.CategoryView{ID: parentID, Name: "Kitchen"}, nil),
			want: outcome{status: 201, body: `{"id":"` + parentID + `","name":"Kitchen","parent_id":null}`},
		},
		{
			name:   "a missing name is refused before the use case is called",
			target: "/v1/categories",
			body:   `{}`,
			want:   outcome{status: 422, code: "validation_failed", field: "name"},
		},
		{
			name:   "a refused name names its field",
			target: "/v1/categories",
			body:   categoryBody,
			mock:   creating(child, usecase.CategoryView{}, domain.ErrInvalidCategoryName),
			want:   outcome{status: 422, code: "validation_failed", field: "name"},
		},
		{
			name:   "a parent that cannot take a child names its field",
			target: "/v1/categories",
			body:   categoryBody,
			mock:   creating(child, usecase.CategoryView{}, domain.ErrInvalidParent),
			want:   outcome{status: 422, code: "validation_failed", field: "parent_id"},
		},
		{
			name:   "a name in use beside it is a conflict",
			target: "/v1/categories",
			body:   categoryBody,
			mock:   creating(child, usecase.CategoryView{}, domain.ErrCategoryNameTaken),
			want:   outcome{status: 409, code: "category_name_taken"},
		},
	})
}
