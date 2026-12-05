package postgres

import (
	"context"

	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
)

// DeleteForArticle removes every comment on the article with the given ID. It returns nil when the article has
// none, so calling it again changes nothing.
func (r *CommentRepo) DeleteForArticle(ctx context.Context, articleID string) error {
	if _, err := r.db.Exec(ctx, `DELETE FROM comments WHERE article_id = $1`, articleID); err != nil {
		return errstack.Wrap(err, "delete comments of article")
	}
	return nil
}
