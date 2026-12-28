package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/domain"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
)

// List returns every category, ordered by name.
func (r *CategoryRepo) List(ctx context.Context) ([]domain.Category, error) {
	rows, err := r.db.Query(ctx,
		`SELECT id, name, coalesce(parent_id::text, '') AS parent_id FROM categories ORDER BY lower(name), id`)
	if err != nil {
		return nil, errstack.Wrap(err, "list categories")
	}
	found, err := pgx.CollectRows(rows, pgx.RowToStructByName[categoryRow])
	if err != nil {
		return nil, errstack.Wrap(err, "list categories")
	}

	categories := make([]domain.Category, len(found))
	for i, row := range found {
		categories[i] = *row.toDomain()
	}
	return categories, nil
}
