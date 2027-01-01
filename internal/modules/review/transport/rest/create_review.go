package rest

import (
	"net/http"

	"github.com/snykk/go-rest-boilerplate/internal/modules/review/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
)

// createReviewRequest is the body of POST /v1/products/{id}/reviews.
type createReviewRequest struct {
	// Rating is 1 to 5.
	Rating int `json:"rating" validate:"required" minimum:"1" maximum:"5" example:"5"`
	// Body is 1 to 2000 characters.
	Body string `json:"body" validate:"required" example:"Keeps the tea warm."`
} // @name CreateReviewRequest

// createReview stores what the caller says about a product they received.
//
//	@Summary		Review a product
//	@Description	Stores the caller's review of a product, once. The caller must have an order with the product that was delivered. The review shows the name of their account.
//	@Tags			review
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id		path		string				true	"Product ID (UUID)"
//	@Param			review	body		createReviewRequest	true	"The review"
//	@Success		201		{object}	reviewResponse
//	@Failure		400		{object}	httpserver.Problem	"malformed_json"
//	@Failure		401		{object}	httpserver.Problem	"unauthenticated"
//	@Failure		403		{object}	httpserver.Problem	"review_not_allowed, or forbidden without the customer role"
//	@Failure		404		{object}	httpserver.Problem	"not_found"
//	@Failure		409		{object}	httpserver.Problem	"review_exists"
//	@Failure		413		{object}	httpserver.Problem	"body_too_large"
//	@Failure		422		{object}	httpserver.Problem	"validation_failed"
//	@Router			/products/{id}/reviews [post]
func (h *Handler) createReview(w http.ResponseWriter, r *http.Request) {
	accountID, ok := caller(w, r)
	if !ok {
		return
	}
	productID, ok := h.productID(w, r)
	if !ok {
		return
	}
	var body createReviewRequest
	if !h.decode(w, r, &body) {
		return
	}

	view, err := h.useCases.CreateReview(r.Context(), usecase.CreateReviewInput{
		ProductID: productID,
		AccountID: accountID,
		Rating:    body.Rating,
		Body:      body.Body,
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}

	httpserver.WriteJSON(w, http.StatusCreated, reviewResponse(view))
}
