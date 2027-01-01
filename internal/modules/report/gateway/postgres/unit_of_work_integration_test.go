//go:build integration

package postgres_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/snykk/go-rest-boilerplate/internal/modules/report/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/report/gateway/postgres"
	"github.com/snykk/go-rest-boilerplate/internal/modules/report/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/id"
	"github.com/snykk/go-rest-boilerplate/internal/testenv"
	"github.com/snykk/go-rest-boilerplate/migrations"
)

// Concurrent sales of one day all count, those of units of work that fail do not, and an event counts once.
func TestUnitOfWork(t *testing.T) {
	pool := testenv.Postgres(t, migrations.FS)
	unit, errLate := postgres.NewUnitOfWork(pool), errors.New("late failure")
	const sales = 20
	eventIDs := make([]string, sales)
	for i := range eventIDs {
		eventIDs[i] = id.New()
	}
	record := func(eventID string, fail error) error {
		return unit.Do(t.Context(), func(repositories usecase.Repositories) error {
			seen, err := repositories.Inbox.Seen(t.Context(), eventID)
			if err != nil || seen {
				return err
			}
			sale := domain.DailySales{Day: monday, Currency: "USD", Orders: 1, Revenue: 100}
			return errors.Join(repositories.Sales.Add(t.Context(), sale), fail)
		})
	}

	if err := record(eventIDs[0], errLate); !errors.Is(err, errLate) {
		t.Fatalf("Do = %v, want %v", err, errLate)
	}
	results := make(chan error, 2*sales)
	for _, eventID := range slices.Concat(eventIDs, eventIDs) {
		go func() { results <- record(eventID, nil) }()
	}
	for range 2 * sales {
		if err := <-results; err != nil {
			t.Errorf("Do = %v, want nil", err)
		}
	}

	got, err := postgres.NewSalesRepo(pool).Between(t.Context(), domain.Period{From: monday, To: monday})
	want := []domain.DailySales{{Day: monday, Currency: "USD", Orders: sales, Revenue: 100 * sales}}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("Between = %+v, %v, want %+v", got, err, want)
	}
}
