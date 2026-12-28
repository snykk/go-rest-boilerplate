package domain_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/domain"
)

// NewCategory trims the name, and refuses one that is empty, over 100 characters or not on one line, and a category
// under itself.
func TestNewCategory(t *testing.T) {
	tCases := []struct {
		name     string
		text     string
		parentID string
		want     domain.CategoryStored
		wantErr  error
	}{
		{
			name:     "a category is made under its parent",
			text:     " Mugs ",
			parentID: "kitchen",
			want:     domain.CategoryStored{ID: "mugs", Name: "Mugs", ParentID: "kitchen"},
		},
		{name: "an empty name is refused", text: " ", wantErr: domain.ErrInvalidCategoryName},
		{
			name:    "a name over 100 characters is refused",
			text:    strings.Repeat("a", 101),
			wantErr: domain.ErrInvalidCategoryName,
		},
		{name: "a name on two lines is refused", text: "Mu\ngs", wantErr: domain.ErrInvalidCategoryName},
		{name: "a category under itself is refused", text: "Mugs", parentID: "mugs", wantErr: domain.ErrInvalidParent},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			category, err := domain.NewCategory("mugs", tc.text, tc.parentID)

			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("NewCategory = %v, want %v", err, tc.wantErr)
			}
			if tc.wantErr == nil && category.Stored() != tc.want {
				t.Errorf("Stored = %+v, want %+v", category.Stored(), tc.want)
			}
		})
	}
}
