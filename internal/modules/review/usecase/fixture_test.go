package usecase_test

import (
	"errors"
	"testing"
	"time"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/review/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/review/usecase"
)

var baseTime = time.Date(2027, 1, 1, 9, 0, 0, 0, time.UTC)

// errStoreDown is a store failing on its own: a connection it cannot make.
var errStoreDown = errors.New("dial tcp: connection refused")

// fixedClock is always at baseTime.
type fixedClock struct{}

func (fixedClock) Now() time.Time { return baseTime }

// fixedID always makes review-1.
type fixedID struct{}

func (fixedID) NewID() string { return "review-1" }

// fixture is the review use cases over mocks, at baseTime, with pages of 2 reviews by default and 5 at most.
type fixture struct {
	reviews  *MockReviewRepository
	products *MockProducts
	orders   *MockOrders
	accounts *MockAccounts
	useCase  *usecase.ReviewUsecase
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	controller := gomock.NewController(t)
	f := &fixture{
		reviews:  NewMockReviewRepository(controller),
		products: NewMockProducts(controller),
		orders:   NewMockOrders(controller),
		accounts: NewMockAccounts(controller),
	}
	f.useCase = usecase.NewReviewUsecase(usecase.ReviewDeps{
		Reviews:  f.reviews,
		Products: f.products,
		Orders:   f.orders,
		Accounts: f.accounts,
		Clock:    fixedClock{},
		IDs:      fixedID{},
		PageSize: usecase.PageSize{Default: 2, Max: 5},
	})
	return f
}

// stored is ada's review of the mug as the store keeps it, and view the same as the use cases return it.
var (
	stored = domain.Review{
		ID:        "review-1",
		ProductID: "mug",
		AccountID: "account-1",
		Author:    "Ada Lovelace",
		Rating:    5,
		Body:      "Holds tea.",
		CreatedAt: baseTime,
	}
	view = usecase.ReviewView{
		ID:        "review-1",
		ProductID: "mug",
		Author:    "Ada Lovelace",
		Rating:    5,
		Body:      "Holds tea.",
		CreatedAt: baseTime,
	}
)
