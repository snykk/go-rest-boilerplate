package usecase_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/usecase"
)

// UpdateCategory replaces the name and the parent of a category, refuses the category as its own parent, and passes
// the store's errors on.
func TestUpdateCategory(t *testing.T) {
	expectUpdate := func(f *fixture) {
		f.categories.EXPECT().Update(gomock.Any(), categoryID, gomock.Any()).
			DoAndReturn(func(
				_ context.Context, _ string, change func(category *domain.Category) error,
			) (*domain.Category, error) {
				category := domain.RestoreCategory(domain.CategoryStored{ID: categoryID, Name: "Old", ParentID: "old"})
				if err := change(category); err != nil {
					return nil, err
				}
				return category, nil
			})
	}
	tCases := []struct {
		name    string
		input   usecase.CategoryInput
		mock    func(f *fixture)
		want    usecase.CategoryView
		wantErr error
	}{
		{
			name:  "the name and the parent are replaced",
			input: usecase.CategoryInput{Name: "Mugs"},
			mock:  expectUpdate,
			want:  usecase.CategoryView{ID: categoryID, Name: "Mugs"},
		},
		{
			name:    "a category cannot be its own parent",
			input:   usecase.CategoryInput{Name: "Mugs", ParentID: categoryID},
			mock:    expectUpdate,
			wantErr: domain.ErrInvalidParent,
		},
		{
			name:  "an unknown category is not found",
			input: usecase.CategoryInput{Name: "Mugs"},
			mock: func(f *fixture) {
				f.categories.EXPECT().Update(gomock.Any(), categoryID, gomock.Any()).Return(nil, domain.ErrCategoryNotFound)
			},
			wantErr: domain.ErrCategoryNotFound,
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			tc.mock(f)

			got, err := f.categoryUseCase.UpdateCategory(t.Context(), categoryID, tc.input)

			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("UpdateCategory = %v, want %v", err, tc.wantErr)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("UpdateCategory = %+v, want %+v", got, tc.want)
			}
		})
	}
}
