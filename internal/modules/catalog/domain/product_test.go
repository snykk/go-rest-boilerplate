package domain_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/domain"
)

var baseTime = time.Date(2026, 11, 25, 9, 0, 0, 0, time.UTC)

// NewProduct makes an active product with its text trimmed, and names the first part that breaks a rule.
func TestNewProduct(t *testing.T) {
	valid := domain.ProductDetails{
		SKU:         "MUG-01",
		Name:        "Mug",
		Description: "A mug.\nHolds tea.",
		CategoryID:  "category-1",
		Price:       1250,
	}
	with := func(change func(details *domain.ProductDetails)) domain.ProductDetails {
		details := valid
		change(&details)
		return details
	}
	tCases := []struct {
		name    string
		details domain.ProductDetails
		want    domain.ProductDetails
		wantErr error
	}{
		{name: "valid details are kept", details: valid, want: valid},
		{
			name:    "the text is trimmed",
			details: with(func(details *domain.ProductDetails) { details.SKU, details.Name = " MUG-01 ", " Mug " }),
			want:    valid,
		},
		{
			name:    "a SKU of 64 characters is kept",
			details: with(func(details *domain.ProductDetails) { details.SKU = strings.Repeat("A", 64) }),
			want:    with(func(details *domain.ProductDetails) { details.SKU = strings.Repeat("A", 64) }),
		},
		{
			name:    "a SKU of 65 characters is refused",
			details: with(func(details *domain.ProductDetails) { details.SKU = strings.Repeat("A", 65) }),
			wantErr: domain.ErrInvalidSKU,
		},
		{
			name:    "a SKU in lower case is refused",
			details: with(func(details *domain.ProductDetails) { details.SKU = "mug-01" }),
			wantErr: domain.ErrInvalidSKU,
		},
		{
			name:    "a missing name is refused",
			details: with(func(details *domain.ProductDetails) { details.Name = " " }),
			wantErr: domain.ErrInvalidName,
		},
		{
			name:    "a name over 200 characters is refused",
			details: with(func(details *domain.ProductDetails) { details.Name = strings.Repeat("é", 201) }),
			wantErr: domain.ErrInvalidName,
		},
		{
			name:    "a description over 5000 characters is refused",
			details: with(func(details *domain.ProductDetails) { details.Description = strings.Repeat("a", 5001) }),
			wantErr: domain.ErrInvalidDescription,
		},
		{
			name:    "a description with a control character is refused",
			details: with(func(details *domain.ProductDetails) { details.Description = "A\x00mug" }),
			wantErr: domain.ErrInvalidDescription,
		},
		{
			name:    "a price of 0 is refused",
			details: with(func(details *domain.ProductDetails) { details.Price = 0 }),
			wantErr: domain.ErrInvalidPrice,
		},
		{
			name:    "a price over 1,000,000,000,000 is refused",
			details: with(func(details *domain.ProductDetails) { details.Price = 1_000_000_000_001 }),
			wantErr: domain.ErrInvalidPrice,
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			product, err := domain.NewProduct("product-1", tc.details, baseTime)

			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("NewProduct = %v, want %v", err, tc.wantErr)
			}
			if tc.wantErr != nil {
				return
			}
			want := domain.ProductStored{
				ID:        "product-1",
				Details:   tc.want,
				Active:    true,
				CreatedAt: baseTime,
				UpdatedAt: baseTime,
			}
			if got := product.Stored(); got != want {
				t.Errorf("Stored = %+v, want %+v", got, want)
			}
		})
	}
}

// Change and SetActive move UpdatedAt to the time of the change; details that are refused, and an activation that
// changes nothing, leave the product as it was.
func TestProductChange(t *testing.T) {
	stored := domain.ProductStored{
		ID:        "product-1",
		Details:   domain.ProductDetails{SKU: "MUG-01", Name: "Mug", CategoryID: "category-1", Price: 1250},
		Active:    true,
		CreatedAt: baseTime,
		UpdatedAt: baseTime,
	}
	later := baseTime.Add(time.Hour)
	product := domain.RestoreProduct(stored)

	refused := stored.Details
	refused.Price = -1
	if err := product.Change(refused, later); !errors.Is(err, domain.ErrInvalidPrice) {
		t.Errorf("Change to a negative price = %v, want %v", err, domain.ErrInvalidPrice)
	}
	product.SetActive(true, later)
	if got := product.Stored(); got != stored {
		t.Errorf("Stored = %+v, want %+v", got, stored)
	}

	changed := stored
	changed.Details.Price, changed.Active, changed.UpdatedAt = 1500, false, later
	if err := product.Change(changed.Details, later); err != nil {
		t.Fatalf("Change = %v, want nil", err)
	}
	product.SetActive(false, later)
	if got := product.Stored(); got != changed {
		t.Errorf("Stored = %+v, want %+v", got, changed)
	}
}
