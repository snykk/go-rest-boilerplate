package rest

import (
	"net/http"

	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
)

// categoryRequest is the body of POST /v1/categories and PUT /v1/categories/{id}.
type categoryRequest struct {
	// Name is 1 to 100 characters.
	Name string `json:"name" validate:"required" example:"Mugs"`
	// ParentID is a category at the top of the tree; absent or null puts this one at the top.
	ParentID *string `json:"parent_id" validate:"omitempty,uuid" example:"0193f0a2-6c1e-7b3d-9a52-3f0f6a1d2c47"`
} // @name CategoryRequest

func (r categoryRequest) input() usecase.CategoryInput {
	input := usecase.CategoryInput{Name: r.Name}
	if r.ParentID != nil {
		input.ParentID = *r.ParentID
	}
	return input
}

// createCategory stores a new category.
//
//	@Summary	Create a category
//	@Tags		catalog
//	@Accept		json
//	@Produce	json
//	@Security	BearerAuth
//	@Param		category	body		categoryRequest	true	"The new category"
//	@Success	201			{object}	categoryResponse
//	@Failure	400			{object}	httpserver.Problem	"malformed_json"
//	@Failure	401			{object}	httpserver.Problem	"unauthenticated"
//	@Failure	403			{object}	httpserver.Problem	"forbidden"
//	@Failure	409			{object}	httpserver.Problem	"category_name_taken"
//	@Failure	413			{object}	httpserver.Problem	"body_too_large"
//	@Failure	422			{object}	httpserver.Problem	"validation_failed"
//	@Router		/categories [post]
func (h *Handler) createCategory(w http.ResponseWriter, r *http.Request) {
	var body categoryRequest
	if !h.decode(w, r, &body) {
		return
	}

	view, err := h.categories.CreateCategory(r.Context(), body.input())
	if err != nil {
		h.fail(w, r, err)
		return
	}

	httpserver.WriteJSON(w, http.StatusCreated, toCategoryResponse(view))
}
