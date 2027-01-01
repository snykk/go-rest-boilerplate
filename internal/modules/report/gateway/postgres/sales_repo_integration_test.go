//go:build integration

package postgres_test

import (
	"slices"
	"testing"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/modules/report/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/report/gateway/postgres"
	"github.com/snykk/go-rest-boilerplate/internal/testenv"
	"github.com/snykk/go-rest-boilerplate/migrations"
)

var monday = time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)

// Between returns the days of the period with its first and its last, by day and then by currency, each as what was
// added to it.
func TestSalesRepo(t *testing.T) {
	repo := postgres.NewSalesRepo(testenv.Postgres(t, migrations.FS))
	tuesday, wednesday := monday.AddDate(0, 0, 1), monday.AddDate(0, 0, 2)
	for _, sales := range []domain.DailySales{
		{Day: wednesday, Currency: "USD", Orders: 1, Revenue: 100},
		{Day: tuesday, Currency: "USD", Orders: 1, Revenue: 2250},
		{Day: tuesday, Currency: "EUR", Orders: 1, Revenue: 900},
		{Day: tuesday, Currency: "USD", Refunds: 250},
		{Day: monday, Currency: "USD", Orders: 1, Revenue: 5000},
		{Day: monday.AddDate(0, 0, -1), Currency: "USD", Orders: 1, Revenue: 100},
	} {
		if err := repo.Add(t.Context(), sales); err != nil {
			t.Fatalf("Add = %v, want nil", err)
		}
	}

	got, err := repo.Between(t.Context(), domain.Period{From: monday, To: tuesday})

	want := []domain.DailySales{
		{Day: monday, Currency: "USD", Orders: 1, Revenue: 5000},
		{Day: tuesday, Currency: "EUR", Orders: 1, Revenue: 900},
		{Day: tuesday, Currency: "USD", Orders: 1, Revenue: 2250, Refunds: 250},
	}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("Between = %+v, %v, want %+v", got, err, want)
	}
	if none, err := repo.Between(t.Context(), domain.Period{}); err != nil || len(none) != 0 {
		t.Errorf("Between of a period without sales = %+v, %v, want none", none, err)
	}
}
