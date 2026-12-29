package rest

import (
	"net/http"

	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
)

// Routes registers the endpoints relative to the prefixes of the groups they go on: GET /orders/{id}/payment on orders,
// POST /orders/{id}/payment on pay, and POST /payments/webhook on webhook. The first two act for the caller: their
// groups must put the caller's auth.Principal in the request's context, as auth.Authenticate does, or they answer 401.
// The group of the POST must also let a repeated Idempotency-Key through only once. The webhook needs no caller: its
// signature says who sent it.
func (h *Handler) Routes(orders, pay, webhook *httpserver.Router) {
	orders.HandleFunc(http.MethodGet, "/orders/{id}/payment", h.listPayments)
	pay.HandleFunc(http.MethodPost, "/orders/{id}/payment", h.startPayment)
	webhook.HandleFunc(http.MethodPost, "/payments/webhook", h.webhook)
}
