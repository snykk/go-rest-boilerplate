package usecase_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/cart/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/cart/usecase"
)

var baseTime = time.Date(2026, 12, 28, 9, 0, 0, 0, time.UTC)

const (
	accountID = "account-1"
	mugID     = "product-mug"
	bowlID    = "product-bowl"
	ttl       = 720 * time.Hour
)

// errStoreDown is a store failing on its own: a connection it cannot make.
var errStoreDown = errors.New("dial tcp: connection refused")

// fixedClock is always at baseTime.
type fixedClock struct{}

func (fixedClock) Now() time.Time { return baseTime }

// directUnit runs work on the fixture's repositories, without a transaction.
type directUnit struct{ repositories usecase.Repositories }

func (u directUnit) Do(_ context.Context, work func(repositories usecase.Repositories) error) error {
	return work(u.repositories)
}

// fixture is the use cases of the cart over mocks, at baseTime.
type fixture struct {
	carts    *MockCartRepository
	inbox    *MockInbox
	products *MockProducts
	useCases *usecase.CartUsecase
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	controller := gomock.NewController(t)
	f := &fixture{
		carts:    NewMockCartRepository(controller),
		inbox:    NewMockInbox(controller),
		products: NewMockProducts(controller),
	}
	f.useCases = usecase.NewCartUsecase(usecase.Deps{
		Carts:    f.carts,
		Unit:     directUnit{repositories: usecase.Repositories{Carts: f.carts, Inbox: f.inbox}},
		Products: f.products,
		Clock:    fixedClock{},
		TTL:      ttl,
	})
	return f
}

// twoMugsAndABowl is the account's cart with two mugs and then a bowl in it.
func twoMugsAndABowl() *domain.Cart {
	return domain.RestoreCart(domain.CartStored{
		AccountID: accountID,
		Lines: []domain.Line{
			{ProductID: mugID, Quantity: 2, AddedAt: baseTime},
			{ProductID: bowlID, Quantity: 1, AddedAt: baseTime},
		},
		UpdatedAt: baseTime,
	})
}

// emptyCart is the account's cart with nothing in it.
func emptyCart() *domain.Cart {
	return domain.RestoreCart(domain.CartStored{AccountID: accountID})
}

// expectUpdate makes the store hold cart and apply the change it is given to it, as a repository does.
func (f *fixture) expectUpdate(cart *domain.Cart) {
	f.carts.EXPECT().Update(gomock.Any(), accountID, gomock.Any()).
		DoAndReturn(func(_ context.Context, _ string, change func(cart *domain.Cart) error) (*domain.Cart, error) {
			if err := change(cart); err != nil {
				return nil, err
			}
			return cart, nil
		})
}

// expectSold makes the catalog, asked for productIDs, sell the products of sold.
func (f *fixture) expectSold(sold map[string]usecase.Product, productIDs ...string) {
	f.products.EXPECT().Active(gomock.Any(), productIDs).Return(sold, nil)
}
