package usecase

import "context"

// ProductPage is one page of active products with the number of all matches and the page bounds that were used.
type ProductPage struct {
	Items  []ProductView
	Total  int
	Limit  int
	Offset int
}

// ListProducts returns the page of active products query selects. An empty Sort means newest first, a Limit of 0 or
// less the default page size, a Limit over its maximum the maximum, and a negative Offset 0. It returns the store's
// error when it fails.
func (u *ProductUsecase) ListProducts(ctx context.Context, query ProductQuery) (ProductPage, error) {
	if query.Sort == "" {
		query.Sort = SortNewest
	}
	if query.Limit <= 0 {
		query.Limit = u.pageSize.Default
	}
	query.Limit, query.Offset = min(query.Limit, u.pageSize.Max), max(query.Offset, 0)

	products, total, err := u.products.List(ctx, query)
	if err != nil {
		return ProductPage{}, err
	}
	return ProductPage{
		Items:  u.viewsOf(products),
		Total:  total,
		Limit:  query.Limit,
		Offset: query.Offset,
	}, nil
}
