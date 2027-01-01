package usecase

import "context"

// ReviewPage is one page of a product's reviews with the number of all and the page bounds that were used.
type ReviewPage struct {
	Items  []ReviewView
	Total  int
	Limit  int
	Offset int
}

// ListReviews returns a page of the product's reviews, newest first. A limit of 0 or less means the default page size,
// one over its maximum the maximum, and a negative offset 0. It returns domain.ErrProductNotFound for an unknown
// product, and the error of a port that fails.
func (u *ReviewUsecase) ListReviews(ctx context.Context, productID string, limit, offset int) (ReviewPage, error) {
	if err := u.checkProduct(ctx, productID); err != nil {
		return ReviewPage{}, err
	}
	if limit <= 0 {
		limit = u.deps.PageSize.Default
	}
	limit, offset = min(limit, u.deps.PageSize.Max), max(offset, 0)

	reviews, total, err := u.deps.Reviews.List(ctx, productID, limit, offset)
	if err != nil {
		return ReviewPage{}, err
	}
	page := ReviewPage{Items: make([]ReviewView, len(reviews)), Total: total, Limit: limit, Offset: offset}
	for i := range reviews {
		page.Items[i] = viewOf(&reviews[i])
	}
	return page, nil
}
