package usecase_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/usecase"
)

var baseTime = time.Date(2026, 12, 28, 9, 0, 0, 0, time.UTC)

const (
	voucherID = "voucher-1"
	accountID = "account-1"
	orderID   = "order-1"
)

// errStoreDown is a store failing on its own: a connection it cannot make.
var errStoreDown = errors.New("dial tcp: connection refused")

// placed is an event about the order.
var placed = usecase.OrderEvent{ID: "event-1", OrderID: orderID}

// fixedClock is always at baseTime.
type fixedClock struct{}

func (fixedClock) Now() time.Time { return baseTime }

// fixedID always returns voucherID.
type fixedID struct{}

func (fixedID) NewID() string { return voucherID }

// directUnit runs work on the fixture's repositories, without a transaction.
type directUnit struct{ repositories usecase.Repositories }

func (u directUnit) Do(_ context.Context, work func(repositories usecase.Repositories) error) error {
	return work(u.repositories)
}

// fixture is the use cases of the vouchers over mocks, at baseTime, with pages of 2 vouchers by default and 5 at most.
// They log into logs, at DEBUG and above.
type fixture struct {
	vouchers       *MockVoucherRepository
	holds          *MockHoldRepository
	inbox          *MockInbox
	logs           *bytes.Buffer
	voucherUseCase *usecase.VoucherUsecase
	holdUseCase    *usecase.HoldUsecase
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	controller := gomock.NewController(t)
	f := &fixture{
		vouchers: NewMockVoucherRepository(controller),
		holds:    NewMockHoldRepository(controller),
		inbox:    NewMockInbox(controller),
		logs:     &bytes.Buffer{},
	}
	f.voucherUseCase = usecase.NewVoucherUsecase(usecase.VoucherDeps{
		Vouchers: f.vouchers,
		Clock:    fixedClock{},
		IDs:      fixedID{},
		PageSize: usecase.PageSize{Default: 2, Max: 5},
	})
	f.holdUseCase = usecase.NewHoldUsecase(usecase.HoldDeps{
		Vouchers: f.vouchers,
		Holds:    f.holds,
		Unit:     directUnit{repositories: usecase.Repositories{Holds: f.holds, Inbox: f.inbox}},
		Clock:    fixedClock{},
		Log:      slog.New(slog.NewJSONHandler(f.logs, &slog.HandlerOptions{Level: slog.LevelDebug})),
	})
	return f
}

// termsFixture are the terms of WELCOME10, 10% off once per account for a day from baseTime.
func termsFixture() domain.Terms {
	return domain.Terms{
		Code:       "WELCOME10",
		Kind:       domain.KindPercent,
		Value:      10,
		ValidFrom:  baseTime,
		ValidUntil: baseTime.Add(24 * time.Hour),
		Quota:      100,
		PerAccount: 1,
	}
}

// storedVoucher is the voucher of termsFixture with 3 uses held and 40 redeemed.
func storedVoucher() *domain.Voucher {
	return domain.RestoreVoucher(domain.VoucherStored{
		ID:        voucherID,
		Terms:     termsFixture(),
		Use:       domain.Use{Held: 3, Redeemed: 40},
		CreatedAt: baseTime,
	})
}

// holdIn is the order's hold of WELCOME10 in state, worth 1000 and expiring at baseTime.
func holdIn(state domain.HoldState) *domain.Hold {
	return domain.RestoreHold(domain.HoldStored{
		OrderID:   orderID,
		VoucherID: voucherID,
		Code:      "WELCOME10",
		AccountID: accountID,
		Discount:  1000,
		State:     state,
		ExpiresAt: baseTime,
	})
}

// expectUpdate makes the store keep hold and apply the change it is given to it, as a repository does.
func (f *fixture) expectUpdate(hold *domain.Hold) {
	f.holds.EXPECT().Update(gomock.Any(), orderID, gomock.Any()).
		DoAndReturn(func(_ context.Context, _ string, change func(hold *domain.Hold) error) error {
			return change(hold)
		})
}
