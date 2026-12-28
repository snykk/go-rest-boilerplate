package rest

import (
	"net/http"

	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
)

// updateCategory replaces a category.
//
//	@Summary	Replace a category
//	@Tags		catalog
//	@Accept		json
//	@Produce	json
//	@Security	BearerAuth
//	@Param		id			path		string			true	"Category ID (UUID)"
//	@Param		category	body		categoryRequest	true	"The category"
//	@Success	200			{object}	categoryResponse
//	@Failure	400			{object}	httpserver.Problem	"malformed_json"
//	@Failure	401			{object}	httpserver.Problem	"unauthenticated"
//	@Failure	403			{object}	httpserver.Problem	"forbidden"
//	@Failure	404			{object}	httpserver.Problem	"not_found"
//	@Failure	409			{object}	httpserver.Problem	"category_name_taken"
//	@Failure	413			{object}	httpserver.Problem	"body_too_large"
//	@Failure	422			{object}	httpserver.Problem	"validation_failed"
//	@Router		/categories/{id} [put]
func (h *Handler) updateCategory(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var body categoryRequest
	if !h.decode(w, r, &body) {
		return
	}

	view, err := h.categories.UpdateCategory(r.Context(), id, body.input())
	if err != nil {
		h.fail(w, r, err)
		return
	}

	httpserver.WriteJSON(w, http.StatusOK, toCategoryResponse(view))
}
