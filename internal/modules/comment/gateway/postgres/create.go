package postgres

import (
	"context"

	"github.com/snykk/go-rest-boilerplate/internal/modules/comment/domain"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
)

// Create inserts comment.
func (r *CommentRepo) Create(ctx context.Context, comment *domain.Comment) error {
	_, err := r.db.Exec(ctx,
		`INSERT INTO comments (`+commentColumns+`) VALUES ($1, $2, $3, $4, $5, $6)`,
		comment.ID(), comment.ArticleID(), comment.AuthorID(), comment.AuthorName(), comment.Body(),
		comment.CreatedAt())
	if err != nil {
		return errstack.Wrap(err, "insert comment")
	}
	return nil
}
