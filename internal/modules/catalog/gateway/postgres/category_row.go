package postgres

import "github.com/snykk/go-rest-boilerplate/internal/modules/catalog/domain"

type categoryRow struct {
	ID       string `db:"id"`
	Name     string `db:"name"`
	ParentID string `db:"parent_id"`
}

func (r categoryRow) toDomain() *domain.Category {
	return domain.RestoreCategory(domain.CategoryStored(r))
}
