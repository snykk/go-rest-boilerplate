//go:build integration

package postgres_test

import (
	"errors"
	"log/slog"
	"sync"
	"testing"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/gateway/postgres"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/clock"
	"github.com/snykk/go-rest-boilerplate/internal/platform/id"
)

// A paid order that its customer cancels at the moment staff ship it is either shipped or refunded: one of the two
// changes it, the other is refused, and only the first is announced.
func TestCancelWhileShipping(t *testing.T) {
	const orders = 20
	pool := newPool(t)
	repo := postgres.NewOrderRepo(pool)
	useCase := usecase.NewOrderUsecase(usecase.OrderDeps{
		Orders: repo,
		Unit:   postgres.NewUnitOfWork(pool),
		Clock:  clock.Real{},
		IDs:    id.Generator{},
		Log:    slog.New(slog.DiscardHandler),
	})

	for range orders {
		accountID := id.New()
		orderID := addOrder(t, repo, accountID, baseTime)
		if _, err := repo.Update(t.Context(), orderID, payAt(baseTime)); err != nil {
			t.Fatalf("Update = %v, want nil", err)
		}
		var cancelErr, shipErr error
		var changing sync.WaitGroup
		changing.Go(func() {
			_, cancelErr = useCase.CancelOrder(t.Context(), usecase.Caller{AccountID: accountID}, orderID)
		})
		changing.Go(func() { _, shipErr = useCase.ShipOrder(t.Context(), orderID, "JNE 0042") })
		changing.Wait()

		want, refused := "order.refund_requested", shipErr
		if cancelErr != nil {
			want, refused = "order.shipped", cancelErr
		}
		if (cancelErr == nil) == (shipErr == nil) || !errors.Is(refused, domain.ErrInvalidTransition) {
			t.Errorf("cancel = %v, ship = %v, want one of them %v", cancelErr, shipErr, domain.ErrInvalidTransition)
		}
		var announced string
		err := pool.QueryRow(t.Context(),
			`SELECT string_agg(type, ' ') FROM order_outbox WHERE payload ->> 'order_id' = $1`, orderID).Scan(&announced)
		if err != nil || announced != want {
			t.Errorf("events = %q, %v, want %s", announced, err, want)
		}
	}
}
