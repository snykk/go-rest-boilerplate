package rest

import (
	"net/http"

	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
)

// shipOrderRequest is the body of POST /v1/orders/{id}/ship.
type shipOrderRequest struct {
	// Tracking is how the customer follows the shipment, from 1 to 100 characters: a carrier and its number, or a link.
	Tracking string `json:"tracking" validate:"required" example:"JNE 0123456789"`
} // @name ShipOrderRequest

// shipOrder records that a paid order left the store.
//
//	@Summary		Ship an order
//	@Description	Records that a paid order left the store. Its customer is emailed the tracking shortly after.
//	@Tags			order
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id			path		string				true	"Order ID (UUID)"
//	@Param			shipment	body		shipOrderRequest	true	"The shipment"
//	@Success		200			{object}	orderResponse
//	@Failure		400			{object}	httpserver.Problem	"malformed_json"
//	@Failure		401			{object}	httpserver.Problem	"unauthenticated"
//	@Failure		403			{object}	httpserver.Problem	"forbidden"
//	@Failure		404			{object}	httpserver.Problem	"not_found"
//	@Failure		409			{object}	httpserver.Problem	"invalid_transition"
//	@Failure		413			{object}	httpserver.Problem	"body_too_large"
//	@Failure		422			{object}	httpserver.Problem	"validation_failed"
//	@Router			/orders/{id}/ship [post]
func (h *Handler) shipOrder(w http.ResponseWriter, r *http.Request) {
	orderID, ok := h.orderID(w, r)
	if !ok {
		return
	}
	var body shipOrderRequest
	if !h.decode(w, r, &body) {
		return
	}

	view, err := h.useCases.ShipOrder(r.Context(), orderID, body.Tracking)
	if err != nil {
		h.fail(w, r, err)
		return
	}

	httpserver.WriteJSON(w, http.StatusOK, toOrderResponse(view))
}
