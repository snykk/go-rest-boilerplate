package rest_test

import (
	"net/http"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/usecase"
)

// GET /categories returns the tree, with an empty array wherever there is no category.
func TestHandlerListCategories(t *testing.T) {
	listing := func(tree []usecase.CategoryView, err error) func(f *fixture) {
		return func(f *fixture) { f.categories.EXPECT().Categories(gomock.Any()).Return(tree, err) }
	}
	checkExchanges(t, http.MethodGet, []exchange{
		{
			name:   "a category carries the ones under it",
			target: "/v1/categories",
			mock: listing([]usecase.CategoryView{
				{ID: "garden", Name: "Garden"},
				{ID: parentID, Name: "Kitchen", Children: []usecase.CategoryView{categoryFixture()}},
			}, nil),
			want: outcome{status: 200, body: `{"items":[{"id":"garden","name":"Garden","children":[]},
				{"id":"` + parentID + `","name":"Kitchen","children":[` + categoryJSON + `]}]}`},
		},
		{
			name:   "no category is an empty array, not null",
			target: "/v1/categories",
			mock:   listing(nil, nil),
			want:   outcome{status: 200, body: `{"items":[]}`},
		},
		{
			name:   "an unexpected error is an internal error that does not leak its cause",
			target: "/v1/categories",
			mock:   listing(nil, errStoreDown),
			want:   outcome{status: 500, code: "internal", logged: "10.0.0.1"},
		},
	})
}
