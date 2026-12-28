package rest

import (
	"net/http"

	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
)

// listCategories returns the category tree.
//
//	@Summary	List categories
//	@Tags		catalog
//	@Produce	json
//	@Success	200	{object}	categoryTreeResponse
//	@Router		/categories [get]
func (h *Handler) listCategories(w http.ResponseWriter, r *http.Request) {
	tree, err := h.categories.Categories(r.Context())
	if err != nil {
		h.fail(w, r, err)
		return
	}

	httpserver.WriteJSON(w, http.StatusOK, toCategoryTreeResponse(tree))
}
