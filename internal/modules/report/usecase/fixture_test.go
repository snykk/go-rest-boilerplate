package usecase_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/report/usecase"
)

var baseTime = time.Date(2026, 12, 28, 9, 0, 0, 0, time.UTC)

// errStoreDown is a store failing on its own: a connection it cannot make.
var errStoreDown = errors.New("dial tcp: connection refused")

// fixedClock is always at baseTime.
type fixedClock struct{}

func (fixedClock) Now() time.Time { return baseTime }

// directUnit runs work on the fixture's repositories, without a transaction.
type directUnit struct {
	repositories usecase.Repositories
}

func (u directUnit) Do(_ context.Context, work func(repositories usecase.Repositories) error) error {
	return work(u.repositories)
}

// fixture is the report use cases over mocks, at baseTime.
type fixture struct {
	sales   *MockSalesRepository
	inbox   *MockInbox
	useCase *usecase.ReportUsecase
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	controller := gomock.NewController(t)
	f := &fixture{sales: NewMockSalesRepository(controller), inbox: NewMockInbox(controller)}
	f.useCase = usecase.NewReportUsecase(usecase.ReportDeps{
		Sales: f.sales,
		Unit:  directUnit{repositories: usecase.Repositories{Sales: f.sales, Inbox: f.inbox}},
		Clock: fixedClock{},
	})
	return f
}
