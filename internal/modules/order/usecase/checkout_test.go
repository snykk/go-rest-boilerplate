package usecase_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/usecase"
)

// checkoutInput checks the cart out to the account's address with WELCOME10, as the customer typed it.
var checkoutInput = usecase.CheckoutInput{AccountID: accountID, AddressID: addressID, VoucherCode: "welcome10"}

func (f *fixture) expectAddress() {
	f.addresses.EXPECT().Address(gomock.Any(), accountID, addressID).Return(addressFixture(), nil)
}

func (f *fixture) expectHold(discount usecase.Discount, err error) {
	f.vouchers.EXPECT().Hold(gomock.Any(), usecase.HoldRequest{
		Code:      "welcome10",
		AccountID: accountID,
		OrderID:   orderID,
		Subtotal:  5000,
		ExpiresAt: baseTime.Add(window),
	}).Return(discount, err)
}

func (f *fixture) expectReserve(err error) {
	f.stock.EXPECT().Reserve(gomock.Any(), orderID, cartItems(), baseTime.Add(window)).Return(err)
}

// welcome10 is what WELCOME10 takes off the cart.
var welcome10 = usecase.Discount{Code: "WELCOME10", Amount: 500}

// Checkout holds the voucher, reserves the stock, and stores the order with the event that announces it, at the prices
// of now and to the address as it is now.
func TestCheckout(t *testing.T) {
	f := newFixture(t)
	f.expectCart()
	f.expectAddress()
	f.expectHold(welcome10, nil)
	f.expectReserve(nil)
	var created domain.OrderStored
	f.orders.EXPECT().Create(gomock.Any(), gomock.Any()).
		DoAndReturn(func(_ context.Context, order *domain.Order) error {
			created = order.Stored()
			return nil
		})
	f.events.EXPECT().Placed(gomock.Any(), contract.OrderPlaced{
		EventID:   eventID,
		OrderID:   orderID,
		AccountID: accountID,
		At:        baseTime,
		Lines: []contract.Line{
			{ProductID: "mug", Quantity: 2, UnitPrice: 1250},
			{ProductID: "teapot", Quantity: 1, UnitPrice: 2500},
		},
		Subtotal:    5000,
		Discount:    500,
		Total:       4500,
		Currency:    "USD",
		VoucherCode: "WELCOME10",
	}).Return(nil)

	got, err := f.useCase.Checkout(t.Context(), checkoutInput)

	want := usecase.OrderView{
		ID:          orderID,
		AccountID:   accountID,
		State:       domain.StatePending,
		Lines:       cartLineViews(),
		Currency:    "USD",
		Subtotal:    5000,
		VoucherCode: "WELCOME10",
		Discount:    500,
		Total:       4500,
		Address:     addressFixture(),
		PlacedAt:    baseTime,
		ExpiresAt:   baseTime.Add(window),
		History:     []domain.HistoryEntry{{State: domain.StatePending, At: baseTime}},
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Checkout = %+v, %v, want %+v", got, err, want)
	}
	if created.ID != orderID || !reflect.DeepEqual(created.Lines, cartLines()) || created.Total != 4500 {
		t.Errorf("stored order = %+v, want the one returned", created)
	}
}

// Without a voucher code, Checkout asks nothing of the vouchers, and has none to give back when it fails.
func TestCheckoutWithoutVoucher(t *testing.T) {
	short := &domain.OutOfStockError{ProductIDs: []string{"mug"}}
	for name, reserved := range map[string]error{"placed": nil, "out of stock": short} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			f.expectCart()
			f.expectAddress()
			f.expectReserve(reserved)
			if reserved == nil {
				f.orders.EXPECT().Create(gomock.Any(), gomock.Any()).Return(nil)
				f.events.EXPECT().Placed(gomock.Any(), gomock.Any()).Return(nil)
			}

			got, err := f.useCase.Checkout(t.Context(), usecase.CheckoutInput{AccountID: accountID, AddressID: addressID})

			if !errors.Is(err, reserved) {
				t.Fatalf("Checkout = %v, want %v", err, reserved)
			}
			if reserved == nil && (got.VoucherCode != "" || got.Discount != 0 || got.Total != 5000) {
				t.Errorf("Checkout = %+v, want no voucher and a total of 5000", got)
			}
		})
	}
}

// A checkout that fails returns the reason and gives back what it held by then, and nothing else.
func TestCheckoutFailures(t *testing.T) {
	short := &domain.OutOfStockError{ProductIDs: []string{"mug"}}
	tCases := []struct {
		name    string
		mock    func(f *fixture)
		want    error
		wantLog string
	}{
		{
			name: "the cart is empty",
			mock: func(f *fixture) { f.carts.EXPECT().Items(gomock.Any(), accountID).Return(nil, nil) },
			want: domain.ErrCartEmpty,
		},
		{
			name: "the cart cannot be read",
			mock: func(f *fixture) { f.carts.EXPECT().Items(gomock.Any(), accountID).Return(nil, errStoreDown) },
			want: errStoreDown,
		},
		{
			name: "the catalog cannot be read",
			mock: func(f *fixture) {
				f.carts.EXPECT().Items(gomock.Any(), accountID).Return(cartItems(), nil)
				f.products.EXPECT().Active(gomock.Any(), gomock.Any()).Return(nil, errStoreDown)
			},
			want: errStoreDown,
		},
		{
			name: "the address is not the account's",
			mock: func(f *fixture) {
				f.expectCart()
				f.addresses.EXPECT().Address(gomock.Any(), accountID, addressID).
					Return(domain.Address{}, domain.ErrAddressNotFound)
			},
			want: domain.ErrAddressNotFound,
		},
		{
			name: "the voucher does not apply",
			mock: func(f *fixture) {
				f.expectCart()
				f.expectAddress()
				f.expectHold(usecase.Discount{}, domain.ErrVoucherNotApplicable)
			},
			want: domain.ErrVoucherNotApplicable,
		},
		{
			name: "the voucher has no use left",
			mock: func(f *fixture) {
				f.expectCart()
				f.expectAddress()
				f.expectHold(usecase.Discount{}, domain.ErrVoucherExhausted)
			},
			want: domain.ErrVoucherExhausted,
		},
		{
			name: "a product is out of stock",
			mock: func(f *fixture) {
				f.expectCart()
				f.expectAddress()
				f.expectHold(welcome10, nil)
				f.expectReserve(short)
				f.vouchers.EXPECT().Release(gomock.Any(), orderID).Return(nil)
			},
			want: short,
		},
		{
			name: "the order cannot be stored",
			mock: func(f *fixture) {
				f.expectCart()
				f.expectAddress()
				f.expectHold(welcome10, nil)
				f.expectReserve(nil)
				f.orders.EXPECT().Create(gomock.Any(), gomock.Any()).Return(errStoreDown)
				f.stock.EXPECT().Release(gomock.Any(), orderID).Return(nil)
				f.vouchers.EXPECT().Release(gomock.Any(), orderID).Return(nil)
			},
			want: errStoreDown,
		},
		{
			name: "the event cannot be stored",
			mock: func(f *fixture) {
				f.expectCart()
				f.expectAddress()
				f.expectHold(welcome10, nil)
				f.expectReserve(nil)
				f.orders.EXPECT().Create(gomock.Any(), gomock.Any()).Return(nil)
				f.events.EXPECT().Placed(gomock.Any(), gomock.Any()).Return(errStoreDown)
				f.stock.EXPECT().Release(gomock.Any(), orderID).Return(nil)
				f.vouchers.EXPECT().Release(gomock.Any(), orderID).Return(nil)
			},
			want: errStoreDown,
		},
		{
			name: "the discount is more than the cart costs",
			mock: func(f *fixture) {
				f.expectCart()
				f.expectAddress()
				f.expectHold(usecase.Discount{Code: "WELCOME10", Amount: 5001}, nil)
				f.expectReserve(nil)
				f.stock.EXPECT().Release(gomock.Any(), orderID).Return(nil)
				f.vouchers.EXPECT().Release(gomock.Any(), orderID).Return(nil)
			},
			want: domain.ErrInvalidOrder,
		},
		{
			name: "what was held cannot be given back either",
			mock: func(f *fixture) {
				f.expectCart()
				f.expectAddress()
				f.expectHold(welcome10, nil)
				f.expectReserve(short)
				f.vouchers.EXPECT().Release(gomock.Any(), orderID).Return(errStoreDown)
			},
			want:    short,
			wantLog: `"msg":"checkout hold not released","held":"voucher","order_id":"id-1"`,
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			tc.mock(f)

			_, err := f.useCase.Checkout(t.Context(), checkoutInput)

			if !errors.Is(err, tc.want) {
				t.Errorf("Checkout = %v, want %v", err, tc.want)
			}
			if logged := f.logs.String(); !strings.Contains(logged, tc.wantLog) || (tc.wantLog == "" && logged != "") {
				t.Errorf("logs = %s, want %q", logged, tc.wantLog)
			}
		})
	}
}

// A checkout names every product of the cart that the store no longer sells, before it holds anything.
func TestCheckoutUnavailableProducts(t *testing.T) {
	f := newFixture(t)
	f.carts.EXPECT().Items(gomock.Any(), accountID).Return(cartItems(), nil)
	f.products.EXPECT().Active(gomock.Any(), gomock.Any()).
		Return(map[string]usecase.Product{"mug": {Name: "Mug", Price: 1250, Currency: "USD"}}, nil)

	_, err := f.useCase.Checkout(t.Context(), checkoutInput)

	unavailable, ok := errors.AsType[*domain.ProductUnavailableError](err)
	if !ok || !reflect.DeepEqual(unavailable.ProductIDs, []string{"teapot"}) {
		t.Errorf("Checkout = %v, want the teapot no longer sold", err)
	}
}

// A checkout gives back what it held even when its client has gone: the context it does that with has not ended.
func TestCheckoutReleasesAfterCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	f := newFixture(t)
	f.expectCart()
	f.expectAddress()
	f.expectHold(welcome10, nil)
	f.expectReserve(nil)
	f.orders.EXPECT().Create(gomock.Any(), gomock.Any()).DoAndReturn(func(ctx context.Context, _ *domain.Order) error {
		cancel()
		return ctx.Err()
	})
	var live []error
	record := func(ctx context.Context, _ string) error {
		live = append(live, ctx.Err())
		return nil
	}
	f.stock.EXPECT().Release(gomock.Any(), orderID).DoAndReturn(record)
	f.vouchers.EXPECT().Release(gomock.Any(), orderID).DoAndReturn(record)

	_, err := f.useCase.Checkout(ctx, checkoutInput)

	if !errors.Is(err, context.Canceled) || !reflect.DeepEqual(live, []error{nil, nil}) {
		t.Errorf("Checkout = %v, released with contexts in state %v, want context canceled, both live", err, live)
	}
}
