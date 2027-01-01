package rest

import (
	"net/http"
	"net/url"
	"strconv"

	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
)

// listReviews returns one page of a product's reviews.
//
//	@Summary		List the reviews of a product
//	@Description	What customers who received the product say about it, newest first.
//	@Tags			review
//	@Produce		json
//	@Param			id		path		string	true	"Product ID (UUID)"
//	@Param			limit	query		int		false	"Page size; 0 or none means the server's default (20 unless configured), and a value above the server's maximum (100 unless configured) means the maximum"	minimum(0)
//	@Param			offset	query		int		false	"Reviews to skip"	minimum(0)
//	@Success		200		{object}	reviewListResponse
//	@Failure		400		{object}	httpserver.Problem	"invalid_query"
//	@Failure		404		{object}	httpserver.Problem	"not_found"
//	@Router			/products/{id}/reviews [get]
func (h *Handler) listReviews(w http.ResponseWriter, r *http.Request) {
	productID, ok := h.productID(w, r)
	if !ok {
		return
	}
	query := r.URL.Query()
	limit, limitOK := countParam(query, "limit")
	offset, offsetOK := countParam(query, "offset")
	if !limitOK || !offsetOK {
		httpserver.WriteProblem(w, r, httpserver.Problem{
			Status: http.StatusBadRequest,
			Code:   "invalid_query",
			Detail: "limit and offset must be whole numbers of 0 or more",
		})
		return
	}

	page, err := h.useCases.ListReviews(r.Context(), productID, limit, offset)
	if err != nil {
		h.fail(w, r, err)
		return
	}

	httpserver.WriteJSON(w, http.StatusOK, toReviewListResponse(page))
}

// countParam returns the whole number of the query's parameter name, 0 when it is absent, and false when it is not one
// of 0 or more.
func countParam(query url.Values, name string) (int, bool) {
	value := query.Get(name)
	if value == "" {
		return 0, true
	}
	count, err := strconv.Atoi(value)
	return count, err == nil && count >= 0
}
