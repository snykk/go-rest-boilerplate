package usecase

import (
	"context"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/modules/cart/domain"
)

// CartView is a cart priced from the catalog.
type CartView struct {
	// Items are the products in the cart, in the order they were added.
	Items []ItemView
	// Subtotal is the total of the items the store still sells, in the minor unit of Currency.
	Subtotal int64
	// Currency is the currency of every price, or "" when the store sells no item of the cart.
	Currency string
}

// ItemView is a product in a cart. One the store no longer sells is not Available, and has no name, price or total.
type ItemView struct {
	ProductID string
	Name      string
	Price     int64
	Quantity  int
	Total     int64
	Available bool
}

// Deps are the ports a CartUsecase works with.
type Deps struct {
	Carts    CartRepository
	Unit     UnitOfWork
	Products Products
	Clock    Clock
	// TTL is how long a cart is kept after its last change.
	TTL time.Duration
}

// CartUsecase runs the use cases on carts. It is safe for concurrent use when its ports are.
type CartUsecase struct {
	carts    CartRepository
	unit     UnitOfWork
	products Products
	clock    Clock
	ttl      time.Duration
}

// NewCartUsecase returns a CartUsecase working with deps.
func NewCartUsecase(deps Deps) *CartUsecase {
	return &CartUsecase{
		carts:    deps.Carts,
		unit:     deps.Unit,
		products: deps.Products,
		clock:    deps.Clock,
		ttl:      deps.TTL,
	}
}

// price returns the view of cart at the catalog's prices now.
func (u *CartUsecase) price(ctx context.Context, cart *domain.Cart) (CartView, error) {
	lines := cart.Lines()
	if len(lines) == 0 {
		return CartView{}, nil
	}
	productIDs := make([]string, len(lines))
	for i, line := range lines {
		productIDs[i] = line.ProductID
	}
	products, err := u.products.Active(ctx, productIDs)
	if err != nil {
		return CartView{}, err
	}

	view := CartView{Items: make([]ItemView, len(lines))}
	for i, line := range lines {
		product, sold := products[line.ProductID]
		item := ItemView{
			ProductID: line.ProductID,
			Name:      product.Name,
			Price:     product.Price,
			Quantity:  line.Quantity,
			Total:     product.Price * int64(line.Quantity),
			Available: sold,
		}
		view.Items[i] = item
		view.Subtotal += item.Total
		if sold {
			view.Currency = product.Currency
		}
	}
	return view, nil
}
