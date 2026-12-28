package rest

import "net/http"

// deleteCategory removes a category with no products, active or not, and no children.
//
//	@Summary	Delete a category
//	@Tags		catalog
//	@Produce	json
//	@Security	BearerAuth
//	@Param		id	path	string	true	"Category ID (UUID)"
//	@Success	204
//	@Failure	401	{object}	httpserver.Problem	"unauthenticated"
//	@Failure	403	{object}	httpserver.Problem	"forbidden"
//	@Failure	404	{object}	httpserver.Problem	"not_found"
//	@Failure	409	{object}	httpserver.Problem	"category_not_empty"
//	@Router		/categories/{id} [delete]
func (h *Handler) deleteCategory(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}

	if err := h.categories.DeleteCategory(r.Context(), id); err != nil {
		h.fail(w, r, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
