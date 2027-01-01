package rest

import (
	"net/http"
	"net/url"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
)

// sales returns what the store sold and gave back, day by day and in total.
//
//	@Summary		Report the sales
//	@Description	What the store sold and gave back on each day of a period and in total, for staff. A day is one in UTC; one without a sale or a refund is left out. Orders are counted on the day they were paid and refunds on the day the money went back. Amounts are in the minor unit of their currency, and each currency is counted on its own.
//	@Tags			report
//	@Produce		json
//	@Security		BearerAuth
//	@Param			from	query		string	false	"First day, such as 2026-12-01; without it the period has 30 days"	format(date)
//	@Param			to		query		string	false	"Last day; without it the period ends today. A period has at most 366 days"	format(date)
//	@Success		200		{object}	salesResponse
//	@Failure		400		{object}	httpserver.Problem	"invalid_query"
//	@Failure		401		{object}	httpserver.Problem	"unauthenticated"
//	@Failure		403		{object}	httpserver.Problem	"forbidden"
//	@Router			/reports/sales [get]
func (h *Handler) sales(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	from, fromOK := dayParam(query, "from")
	to, toOK := dayParam(query, "to")
	if !fromOK || !toOK {
		httpserver.WriteProblem(w, r, invalidQuery("from and to must be dates, such as 2026-12-01"))
		return
	}

	report, err := h.useCases.Sales(r.Context(), from, to)
	if err != nil {
		h.fail(w, r, err)
		return
	}

	httpserver.WriteJSON(w, http.StatusOK, toSalesResponse(report))
}

// dayParam returns the date of the query's parameter name, zero when it is absent, and false when it is not one.
func dayParam(query url.Values, name string) (time.Time, bool) {
	value := query.Get(name)
	if value == "" {
		return time.Time{}, true
	}
	day, err := time.Parse(time.DateOnly, value)
	return day, err == nil
}
