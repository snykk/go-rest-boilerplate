package rest

import (
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/usecase"
)

// orderResponse is an order as it was when the customer checked out, with where it stands. Amounts are in the minor
// unit of the currency.
type orderResponse struct {
	ID        string          `json:"id" example:"0193f0a2-6c1e-7b3d-9a52-3f0f6a1d2c50"`
	AccountID string          `json:"account_id" example:"0193f0a2-6c1e-7b3d-9a52-3f0f6a1d2c44"`
	State     domain.State    `json:"state" swaggertype:"string" enums:"pending,paid,shipped,delivered,cancelled,refund_pending,refunded" example:"pending"`
	Lines     []lineResponse  `json:"lines"`
	Currency  string          `json:"currency" example:"USD"`
	Subtotal  int64           `json:"subtotal" example:"2500"`
	Voucher   string          `json:"voucher_code,omitempty" example:"WELCOME10"`
	Discount  int64           `json:"discount" example:"250"`
	Total     int64           `json:"total" example:"2250"`
	Address   addressResponse `json:"address"`
	// PaymentID is the payment that paid the order; absent until then.
	PaymentID string `json:"payment_id,omitempty" example:"0193f0a2-6c1e-7b3d-9a52-3f0f6a1d2c60"`
	// Tracking is how the shipment is followed; absent until the order is shipped.
	Tracking string    `json:"tracking,omitempty" example:"JNE 0123456789"`
	PlacedAt time.Time `json:"placed_at"`
	// ExpiresAt is when a pending order is cancelled unless it was paid.
	ExpiresAt time.Time `json:"expires_at"`
	// History is what happened to the order, oldest first.
	History []historyResponse `json:"history"`
} // @name Order

// lineResponse is a product of an order or of a preview.
type lineResponse struct {
	ProductID string `json:"product_id" example:"0193f0a2-6c1e-7b3d-9a52-3f0f6a1d2c46"`
	Name      string `json:"name" example:"Stoneware mug"`
	Quantity  int    `json:"quantity" example:"2"`
	UnitPrice int64  `json:"unit_price" example:"1250"`
	Total     int64  `json:"total" example:"2500"`
} // @name OrderLine

// addressResponse is where an order goes.
type addressResponse struct {
	Recipient  string `json:"recipient" example:"Ada Lovelace"`
	Phone      string `json:"phone" example:"+44 20 7946 0000"`
	Street     string `json:"street" example:"12 St James's Square"`
	City       string `json:"city" example:"London"`
	PostalCode string `json:"postal_code" example:"SW1Y 4JH"`
	Note       string `json:"note" example:"Leave it with the porter"`
} // @name OrderAddress

// historyResponse is something that happened to an order.
type historyResponse struct {
	// State is the one it left the order in.
	State domain.State `json:"state" swaggertype:"string" enums:"pending,paid,shipped,delivered,cancelled,refund_pending,refunded" example:"cancelled"`
	// Note says why, such as expired, customer or staff for a cancelled order, or why a payment failed; it may be
	// empty.
	Note string    `json:"note" example:"expired"`
	At   time.Time `json:"at"`
} // @name OrderHistoryEntry

// orderListResponse is one page of orders.
type orderListResponse struct {
	// Items is an empty array, never null, when the page holds no orders.
	Items  []orderResponse `json:"items"`
	Total  int             `json:"total" example:"1"`
	Limit  int             `json:"limit" example:"20"`
	Offset int             `json:"offset" example:"0"`
} // @name OrderList

func toOrderResponse(view usecase.OrderView) orderResponse {
	response := orderResponse{
		ID:        view.ID,
		AccountID: view.AccountID,
		State:     view.State,
		Lines:     toLineResponses(view.Lines),
		Currency:  view.Currency,
		Subtotal:  view.Subtotal,
		Voucher:   view.VoucherCode,
		Discount:  view.Discount,
		Total:     view.Total,
		Address:   addressResponse(view.Address),
		PaymentID: view.PaymentID,
		Tracking:  view.Tracking,
		PlacedAt:  view.PlacedAt,
		ExpiresAt: view.ExpiresAt,
		History:   make([]historyResponse, len(view.History)),
	}
	for i, entry := range view.History {
		response.History[i] = historyResponse(entry)
	}
	return response
}

func toLineResponses(views []usecase.LineView) []lineResponse {
	lines := make([]lineResponse, len(views))
	for i, view := range views {
		lines[i] = lineResponse(view)
	}
	return lines
}

func toOrderListResponse(page usecase.OrderPage) orderListResponse {
	response := orderListResponse{
		Items:  make([]orderResponse, len(page.Items)),
		Total:  page.Total,
		Limit:  page.Limit,
		Offset: page.Offset,
	}
	for i, view := range page.Items {
		response.Items[i] = toOrderResponse(view)
	}
	return response
}
