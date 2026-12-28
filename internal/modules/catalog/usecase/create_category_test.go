package usecase_test

import (
	"errors"
	"reflect"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/usecase"
)

// CreateCategory stores a valid category under a new ID, refuses a blank name before it reaches the store, and passes
// the store's errors on.
func TestCreateCategory(t *testing.T) {
	stored := domain.RestoreCategory(domain.CategoryStored{ID: "id-1", Name: "Mugs", ParentID: categoryID})
	storeReturns := func(err error) func(f *fixture) {
		return func(f *fixture) { f.categories.EXPECT().Create(gomock.Any(), stored).Return(err) }
	}
	tCases := []struct {
		name    string
		input   usecase.CategoryInput
		mock    func(f *fixture)
		want    usecase.CategoryView
		wantErr error
	}{
		{
			name:  "a valid category is stored",
			input: usecase.CategoryInput{Name: " Mugs ", ParentID: categoryID},
			mock:  storeReturns(nil),
			want:  usecase.CategoryView{ID: "id-1", Name: "Mugs", ParentID: categoryID},
		},
		{
			name:    "a blank name is refused and not stored",
			input:   usecase.CategoryInput{Name: " "},
			mock:    func(*fixture) {},
			wantErr: domain.ErrInvalidCategoryName,
		},
		{
			name:    "a parent that cannot take a child is refused",
			input:   usecase.CategoryInput{Name: "Mugs", ParentID: categoryID},
			mock:    storeReturns(domain.ErrInvalidParent),
			wantErr: domain.ErrInvalidParent,
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			tc.mock(f)

			got, err := f.categoryUseCase.CreateCategory(t.Context(), tc.input)

			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("CreateCategory = %v, want %v", err, tc.wantErr)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("CreateCategory = %+v, want %+v", got, tc.want)
			}
		})
	}
}
