package rest

import (
	"net/http"
	"net/url"
	"strconv"

	"github.com/google/uuid"

	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
)

// maxSearchLen is the most characters a name search may have.
const maxSearchLen = 100

// listProducts returns one page of active products.
//
//	@Summary	List products
//	@Tags		catalog
//	@Produce	json
//	@Param		category	query		string	false	"Only products of this category (UUID), not of the ones under it"
//	@Param		min_price	query		int		false	"Lowest price, in the minor unit of the currency; 0 means no bound"		minimum(0)
//	@Param		max_price	query		int		false	"Highest price, in the minor unit of the currency; 0 means no bound"	minimum(0)
//	@Param		q			query		string	false	"Part of the name, in any case"	maxlength(100)
//	@Param		sort		query		string	false	"Order"	Enums(newest, name, price)	default(newest)
//	@Param		limit		query		int		false	"Page size; 0 or none means the server's default (20 unless configured), and a value above the server's maximum (100 unless configured) means the maximum"	minimum(0)
//	@Param		offset		query		int		false	"Products to skip"	minimum(0)
//	@Success	200			{object}	productListResponse
//	@Failure	400			{object}	httpserver.Problem	"invalid_query"
//	@Router		/products [get]
func (h *Handler) listProducts(w http.ResponseWriter, r *http.Request) {
	query, detail := productQuery(r.URL.Query())
	if detail != "" {
		httpserver.WriteProblem(w, r, httpserver.Problem{
			Status: http.StatusBadRequest,
			Code:   "invalid_query",
			Detail: detail,
		})
		return
	}

	page, err := h.products.ListProducts(r.Context(), query)
	if err != nil {
		h.fail(w, r, err)
		return
	}

	httpserver.WriteJSON(w, http.StatusOK, toProductListResponse(page))
}

// productQuery returns the query that values hold, or what is wrong with the first value it refuses.
func productQuery(values url.Values) (query usecase.ProductQuery, detail string) {
	if category := values.Get("category"); category != "" {
		id, err := uuid.Parse(category)
		if err != nil {
			return usecase.ProductQuery{}, "category must be a UUID"
		}
		query.CategoryID = id.String()
	}
	query.Text = values.Get("q")
	if len([]rune(query.Text)) > maxSearchLen {
		return usecase.ProductQuery{}, "q must be at most 100 characters"
	}
	query.Sort = usecase.ProductSort(values.Get("sort"))
	switch query.Sort {
	case "", usecase.SortNewest, usecase.SortName, usecase.SortPrice:
	default:
		return usecase.ProductQuery{}, "sort must be newest, name or price"
	}

	numbers := map[string]int64{"min_price": 0, "max_price": 0, "limit": 0, "offset": 0}
	for _, key := range []string{"min_price", "max_price", "limit", "offset"} {
		if value := values.Get(key); value != "" {
			number, err := strconv.ParseInt(value, 10, 64)
			if err != nil || number < 0 {
				return usecase.ProductQuery{}, key + " must be a whole number of 0 or more"
			}
			numbers[key] = number
		}
	}
	query.MinPrice, query.MaxPrice = numbers["min_price"], numbers["max_price"]
	query.Limit, query.Offset = int(numbers["limit"]), int(numbers["offset"])
	return query, ""
}
