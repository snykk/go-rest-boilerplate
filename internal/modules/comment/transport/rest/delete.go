package rest

import (
	"net/http"

	"github.com/snykk/go-rest-boilerplate/internal/modules/comment/usecase"
	identitycontract "github.com/snykk/go-rest-boilerplate/internal/modules/identity/contract"
)

// delete removes a comment for its author or for an editor.
//
//	@Summary		Delete a comment
//	@Description	The comment's author may delete it, and so may an editor; anyone else is forbidden.
//	@Tags			comments
//	@Security		BearerAuth
//	@Param			id	path	string	true	"Comment ID: a UUID written as 36 hexadecimal digits and hyphens, in either case; any other spelling is not_found"
//	@Success		204
//	@Failure		401	{object}	httpserver.Problem	"unauthenticated"
//	@Failure		403	{object}	httpserver.Problem	"forbidden"
//	@Failure		404	{object}	httpserver.Problem	"not_found"
//	@Router			/comments/{id} [delete]
func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	principal, ok := caller(w, r)
	if !ok {
		return
	}
	id, ok := parseID(r.PathValue("id"))
	if !ok {
		notFound(w, r)
		return
	}

	err := h.useCases.Delete(r.Context(), usecase.DeleteInput{
		ID:             id,
		CallerID:       principal.ID,
		CallerIsEditor: principal.HasRole(identitycontract.RoleEditor),
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
