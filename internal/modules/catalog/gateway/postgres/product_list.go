package postgres

import (
	"context"
	"strings"

	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
)

// productFilter keeps the active products a query selects. Its arguments are the ones productFilterArgs returns.
const productFilter = ` WHERE active
	AND ($1::uuid IS NULL OR category_id = $1)
	AND ($2::bigint = 0 OR price >= $2)
	AND ($3::bigint = 0 OR price <= $3)
	AND ($4::text = '' OR name ILIKE $4)`

// productOrders are the ORDER BY clauses of the sorts a query may ask for. The ID breaks ties, so pages do not
// overlap.
var productOrders = map[usecase.ProductSort]string{
	usecase.SortNewest: "created_at DESC, id DESC",
	usecase.SortName:   "lower(name), id",
	usecase.SortPrice:  "price, id",
}

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

func productFilterArgs(query usecase.ProductQuery) []any {
	var category *string
	if query.CategoryID != "" {
		category = &query.CategoryID
	}
	text := ""
	if query.Text != "" {
		text = "%" + likeEscaper.Replace(query.Text) + "%"
	}
	return []any{category, query.MinPrice, query.MaxPrice, text}
}

// List returns the page of active products query selects, in the order of query.Sort, newest first for a sort it does
// not know, and the number of all matches. The text of the query is matched as it is: "%" and "_" stand for
// themselves.
func (r *ProductRepo) List(ctx context.Context, query usecase.ProductQuery) ([]domain.Product, int, error) {
	order, ok := productOrders[query.Sort]
	if !ok {
		order = productOrders[usecase.SortNewest]
	}
	filter := productFilterArgs(query)

	rows, err := r.db.Query(ctx,
		`SELECT `+productColumns+` FROM products`+productFilter+` ORDER BY `+order+` LIMIT $5 OFFSET $6`,
		append(filter, query.Limit, query.Offset)...)
	if err != nil {
		return nil, 0, errstack.Wrap(err, "list products")
	}
	products, err := collectProducts(rows)
	if err != nil {
		return nil, 0, errstack.Wrap(err, "list products")
	}

	var total int
	err = r.db.QueryRow(ctx, `SELECT count(*) FROM products`+productFilter, filter...).Scan(&total)
	if err != nil {
		return nil, 0, errstack.Wrap(err, "count products")
	}
	return products, total, nil
}
