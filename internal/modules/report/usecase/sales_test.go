package usecase_test

import (
	"errors"
	"slices"
	"testing"
	"time"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/report/domain"
)

// Sales returns the days of the period, 30 up to today unless it is asked for others, with their totals.
func TestSales(t *testing.T) {
	f := newFixture(t)
	today := domain.DayOf(baseTime)
	period := domain.Period{From: today.AddDate(0, 0, -29), To: today}
	days := []domain.DailySales{
		{Day: today.AddDate(0, 0, -1), Currency: "USD", Orders: 2, Revenue: 5000},
		{Day: today, Currency: "USD", Refunds: 2250},
	}
	f.sales.EXPECT().Between(gomock.Any(), period).Return(days, nil)

	got, err := f.useCase.Sales(t.Context(), time.Time{}, time.Time{})

	if err != nil || got.Period != period || !slices.Equal(got.Days, days) {
		t.Errorf("Sales = %+v, %v, want %+v of %+v", got, err, days, period)
	}
	if want := []domain.Total{{Currency: "USD", Orders: 2, Revenue: 5000, Refunds: 2250}}; !slices.Equal(got.Totals, want) {
		t.Errorf("totals = %+v, want %+v", got.Totals, want)
	}
}

// Sales refuses a period that ends before it starts without asking the store, and returns the store's error.
func TestSalesErrors(t *testing.T) {
	f := newFixture(t)
	f.sales.EXPECT().Between(gomock.Any(), gomock.Any()).Return(nil, errStoreDown)

	if _, err := f.useCase.Sales(t.Context(), time.Time{}, time.Time{}); !errors.Is(err, errStoreDown) {
		t.Errorf("Sales = %v, want %v", err, errStoreDown)
	}
	_, err := f.useCase.Sales(t.Context(), baseTime.AddDate(0, 0, 1), baseTime)
	if !errors.Is(err, domain.ErrInvalidPeriod) {
		t.Errorf("Sales = %v, want %v", err, domain.ErrInvalidPeriod)
	}
}
