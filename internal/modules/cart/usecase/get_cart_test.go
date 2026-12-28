package usecase_test

import (
	"errors"
	"reflect"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/cart/usecase"
)

// GetCart prices each product from the catalog and sums them. A product the store no longer sells stays in the cart,
// not available and out of the subtotal.
func TestGetCart(t *testing.T) {
	mug := usecase.Product{Name: "Mug", Price: 1250, Currency: "USD"}
	bowl := usecase.Product{Name: "Bowl", Price: 900, Currency: "USD"}
	twoMugs := usecase.ItemView{ProductID: mugID, Name: "Mug", Price: 1250, Quantity: 2, Total: 2500, Available: true}
	tCases := []struct {
		name    string
		mock    func(f *fixture)
		want    usecase.CartView
		wantErr error
	}{
		{
			name: "every product is priced",
			mock: func(f *fixture) {
				f.carts.EXPECT().ByAccount(gomock.Any(), accountID).Return(twoMugsAndABowl(), nil)
				f.expectSold(map[string]usecase.Product{mugID: mug, bowlID: bowl}, mugID, bowlID)
			},
			want: usecase.CartView{
				Items: []usecase.ItemView{
					twoMugs,
					{ProductID: bowlID, Name: "Bowl", Price: 900, Quantity: 1, Total: 900, Available: true},
				},
				Subtotal: 3400,
				Currency: "USD",
			},
		},
		{
			name: "a product gone inactive counts for nothing",
			mock: func(f *fixture) {
				f.carts.EXPECT().ByAccount(gomock.Any(), accountID).Return(twoMugsAndABowl(), nil)
				f.expectSold(map[string]usecase.Product{mugID: mug}, mugID, bowlID)
			},
			want: usecase.CartView{
				Items:    []usecase.ItemView{twoMugs, {ProductID: bowlID, Quantity: 1}},
				Subtotal: 2500,
				Currency: "USD",
			},
		},
		{
			name: "an empty cart does not ask the catalog",
			mock: func(f *fixture) { f.carts.EXPECT().ByAccount(gomock.Any(), accountID).Return(emptyCart(), nil) },
		},
		{
			name:    "a store failure passes through",
			mock:    func(f *fixture) { f.carts.EXPECT().ByAccount(gomock.Any(), accountID).Return(nil, errStoreDown) },
			wantErr: errStoreDown,
		},
		{
			name: "a catalog failure passes through",
			mock: func(f *fixture) {
				f.carts.EXPECT().ByAccount(gomock.Any(), accountID).Return(twoMugsAndABowl(), nil)
				f.products.EXPECT().Active(gomock.Any(), gomock.Any()).Return(nil, errStoreDown)
			},
			wantErr: errStoreDown,
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			tc.mock(f)

			got, err := f.useCases.GetCart(t.Context(), accountID)

			if !reflect.DeepEqual(got, tc.want) || !errors.Is(err, tc.wantErr) {
				t.Errorf("GetCart = %+v, %v, want %+v, %v", got, err, tc.want, tc.wantErr)
			}
		})
	}
}
