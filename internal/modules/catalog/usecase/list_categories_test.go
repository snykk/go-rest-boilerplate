package usecase_test

import (
	"errors"
	"reflect"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/usecase"
)

// Categories puts each category under its parent and keeps the store's order at both levels.
func TestCategories(t *testing.T) {
	category := func(id, name, parentID string) domain.Category {
		return *domain.RestoreCategory(domain.CategoryStored{ID: id, Name: name, ParentID: parentID})
	}
	tCases := []struct {
		name     string
		stored   []domain.Category
		storeErr error
		want     []usecase.CategoryView
	}{
		{
			name: "a child is listed under its parent, wherever the store lists it",
			stored: []domain.Category{
				category("glasses", "Glasses", "kitchen"),
				category("garden", "Garden", ""),
				category("kitchen", "Kitchen", ""),
				category("mugs", "Mugs", "kitchen"),
			},
			want: []usecase.CategoryView{
				{ID: "garden", Name: "Garden"},
				{
					ID:   "kitchen",
					Name: "Kitchen",
					Children: []usecase.CategoryView{
						{ID: "glasses", Name: "Glasses", ParentID: "kitchen"},
						{ID: "mugs", Name: "Mugs", ParentID: "kitchen"},
					},
				},
			},
		},
		{name: "no category gives an empty tree"},
		{name: "a store failure passes through", storeErr: errStoreDown},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			f.categories.EXPECT().List(gomock.Any()).Return(tc.stored, tc.storeErr)

			got, err := f.categoryUseCase.Categories(t.Context())

			if !errors.Is(err, tc.storeErr) {
				t.Fatalf("Categories = %v, want %v", err, tc.storeErr)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("Categories = %+v, want %+v", got, tc.want)
			}
		})
	}
}
