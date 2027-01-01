package event

import (
	"context"
	"encoding/json"

	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/notification/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
	"github.com/snykk/go-rest-boilerplate/internal/platform/outbox"
)

// stockAvailable makes the alerts that waited for the product due.
func (h *StockHandler) stockAvailable(ctx context.Context, event outbox.Event) error {
	var stock contract.StockAvailable
	if err := json.Unmarshal(event.Payload, &stock); err != nil {
		return errstack.Wrap(err, "decode "+contract.TypeStockAvailable)
	}
	return h.useCases.MarkAlertsDue(ctx, usecase.StockAvailable{ProductID: stock.ProductID, At: stock.At})
}
