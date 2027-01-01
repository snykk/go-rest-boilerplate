package usecase

import (
	"context"

	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/domain"
)

// announcer announces what changes of the stock mean to other modules.
type announcer struct {
	clock Clock
	ids   IDGenerator
}

// available announces to events each product that one of updates made available.
func (a announcer) available(ctx context.Context, events Events, updates ...domain.StockUpdate) error {
	for _, update := range updates {
		if !update.BecameAvailable() {
			continue
		}
		err := events.StockAvailable(ctx, contract.StockAvailable{
			EventID:   a.ids.NewID(),
			ProductID: update.After.ProductID,
			At:        a.clock.Now(),
			Available: update.After.Available(),
		})
		if err != nil {
			return err
		}
	}
	return nil
}
