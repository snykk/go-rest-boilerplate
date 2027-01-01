package rest

import (
	"net/http"
	"net/url"
	"strconv"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
)

// listOrders returns one page of the caller's orders, or of everyone's to staff.
//
//	@Summary		List orders
//	@Description	The caller's orders, newest first; staff get everyone's.
//	@Tags			order
//	@Produce		json
//	@Security		BearerAuth
//	@Param			state	query		string	false	"Only the orders in this state"	Enums(pending, paid, shipped, delivered, cancelled, refund_pending, refunded)
//	@Param			limit	query		int	false	"Page size; 0 or none means the server's default (20 unless configured), and a value above the server's maximum (100 unless configured) means the maximum"	minimum(0)
//	@Param			offset	query		int	false	"Orders to skip"	minimum(0)
//	@Success		200		{object}	orderListResponse
//	@Failure		400		{object}	httpserver.Problem	"invalid_query"
//	@Failure		401		{object}	httpserver.Problem	"unauthenticated"
//	@Router			/orders [get]
func (h *Handler) listOrders(w http.ResponseWriter, r *http.Request) {
	reader, ok := caller(w, r)
	if !ok {
		return
	}
	query := r.URL.Query()
	limit, limitOK := countParam(query, "limit")
	offset, offsetOK := countParam(query, "offset")
	if !limitOK || !offsetOK {
		httpserver.WriteProblem(w, r, invalidQuery("limit and offset must be whole numbers of 0 or more"))
		return
	}
	state := domain.State(query.Get("state"))
	if state != "" && !state.Valid() {
		httpserver.WriteProblem(w, r, invalidQuery("state must be one an order can be in, such as paid"))
		return
	}

	page, err := h.useCases.ListOrders(r.Context(), reader, usecase.ListInput{
		State:  state,
		Limit:  limit,
		Offset: offset,
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}

	httpserver.WriteJSON(w, http.StatusOK, toOrderListResponse(page))
}

func invalidQuery(detail string) httpserver.Problem {
	return httpserver.Problem{Status: http.StatusBadRequest, Code: "invalid_query", Detail: detail}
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
