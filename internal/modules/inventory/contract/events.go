package contract

import "time"

// Stream is the stream that carries the module's events.
const Stream = "events.inventory"

// TypeStockAvailable is the type of StockAvailable, as the stream names it. Its payload is the struct, as JSON.
const TypeStockAvailable = "stock.available"

// StockAvailable announces that a product of which no unit was available has some again, or for the first time.
type StockAvailable struct {
	EventID   string    `json:"event_id"`
	ProductID string    `json:"product_id"`
	At        time.Time `json:"at"`
	// Available is the number of units an order could reserve when the product became available.
	Available int `json:"available"`
}
