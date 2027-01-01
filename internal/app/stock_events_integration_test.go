//go:build integration

package app_test

import (
	"encoding/json"
	"testing"

	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/contract"
)

// wantStockEvents fails the test unless the stock's stream holds count events, each that the product became available.
func (s *shop) wantStockEvents(t *testing.T, productID, step string, count int) {
	t.Helper()
	entries, err := s.deps.Redis.XRange(t.Context(), contract.Stream, "-", "+").Result()
	if err != nil {
		t.Fatalf("%s: XRANGE = %v, want nil", step, err)
	}
	if len(entries) != count {
		t.Errorf("%s: events = %v, want %d", step, entries, count)
	}
	for _, entry := range entries {
		var event contract.StockAvailable
		payload, _ := entry.Values["payload"].(string)
		if err := json.Unmarshal([]byte(payload), &event); err != nil {
			t.Fatalf("%s: payload %q = %v, want an event", step, payload, err)
		}
		if entry.Values["type"] != contract.TypeStockAvailable || event.ProductID != productID {
			t.Errorf("%s: event = %v, want that the product is available", step, entry.Values)
		}
	}
}

// A product is announced as available when it is first counted, and again when the order that took its last unit is
// cancelled, but not when a count adds to what is available.
func TestServiceStockAvailable(t *testing.T) {
	s := newShop(t)
	s.startWorkers(t)
	mug := s.addProduct(t, "MUG-01", 1250, 1, s.staff)
	s.setItem(t, mug, 1, s.ada.token)
	orderID := s.order(t, s.ada)
	s.settle(t)
	s.wantAvailable(t, mug, "after the order", 0)
	s.wantStockEvents(t, mug, "after the order", 1)

	wantStatus(t, s.do("POST", "/v1/orders/"+orderID+"/cancel", "", s.ada.token), 200, "cancel")
	s.settle(t)
	s.wantAvailable(t, mug, "after the cancel", 1)
	s.wantStockEvents(t, mug, "after the cancel", 2)

	wantStatus(t, s.do("PUT", "/v1/products/"+mug+"/stock", `{"on_hand":5}`, s.staff), 200, "count")
	s.settle(t)
	s.wantStockEvents(t, mug, "after the count", 2)
}
