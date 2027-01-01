package usecase_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strconv"
	"testing"
	"time"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/usecase"
)

var baseTime = time.Date(2026, 12, 28, 9, 0, 0, 0, time.UTC)

const (
	accountID  = "account-1"
	orderID    = "order-1"
	paymentID  = "payment-1"
	intentID   = "pi_1"
	confirmURL = "http://pay.test/pi_1"

	reconcileAfter = 2 * time.Minute
)

// errStoreDown is a store failing on its own: a connection it cannot make.
var errStoreDown = errors.New("dial tcp: connection refused")

// fixedClock is always at baseTime.
type fixedClock struct{}

func (fixedClock) Now() time.Time { return baseTime }

// countingIDs returns id-1, id-2 and so on.
type countingIDs struct{ made int }

func (c *countingIDs) NewID() string {
	c.made++
	return "id-" + strconv.Itoa(c.made)
}

// directUnit runs work on the fixture's repositories, without a transaction, and then fails with fail.
type directUnit struct {
	repositories usecase.Repositories
	fail         error
}

func (u *directUnit) Do(_ context.Context, work func(repositories usecase.Repositories) error) error {
	if err := work(u.repositories); err != nil {
		return err
	}
	return u.fail
}

// fixture is the payment use cases over mocks, at baseTime. They log into logs, at every level.
type fixture struct {
	payments *MockPaymentRepository
	refunds  *MockRefundRepository
	webhooks *MockWebhookEvents
	events   *MockEvents
	orders   *MockOrders
	provider *MockProvider
	unit     *directUnit
	logs     *bytes.Buffer
	useCase  *usecase.PaymentUsecase
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	controller := gomock.NewController(t)
	f := &fixture{
		payments: NewMockPaymentRepository(controller),
		refunds:  NewMockRefundRepository(controller),
		webhooks: NewMockWebhookEvents(controller),
		events:   NewMockEvents(controller),
		orders:   NewMockOrders(controller),
		provider: NewMockProvider(controller),
		logs:     &bytes.Buffer{},
	}
	f.unit = &directUnit{repositories: usecase.Repositories{
		Payments:      f.payments,
		Refunds:       f.refunds,
		WebhookEvents: f.webhooks,
		Events:        f.events,
	}}
	f.useCase = usecase.NewPaymentUsecase(usecase.PaymentDeps{
		Payments:       f.payments,
		Refunds:        f.refunds,
		Unit:           f.unit,
		Orders:         f.orders,
		Provider:       f.provider,
		Clock:          fixedClock{},
		IDs:            &countingIDs{},
		Log:            slog.New(slog.NewJSONHandler(f.logs, &slog.HandlerOptions{Level: slog.LevelDebug})),
		ReconcileAfter: reconcileAfter,
	})
	return f
}

// paymentIn is the account's payment of 2250 for its order, in state.
func paymentIn(state domain.State) *domain.Payment {
	stored := domain.PaymentStored{
		ID:        paymentID,
		OrderID:   orderID,
		AccountID: accountID,
		Amount:    2250,
		Currency:  "USD",
		State:     state,
		CreatedAt: baseTime.Add(-time.Minute),
	}
	if state != domain.StateCreated {
		stored.IntentID, stored.ConfirmURL = intentID, confirmURL
	}
	return domain.RestorePayment(stored)
}

// viewIn is paymentIn as the use cases return it.
func viewIn(state domain.State) usecase.PaymentView {
	stored := paymentIn(state).Stored()
	return usecase.PaymentView{
		ID:         stored.ID,
		OrderID:    stored.OrderID,
		State:      stored.State,
		Amount:     stored.Amount,
		Currency:   stored.Currency,
		IntentID:   stored.IntentID,
		ConfirmURL: stored.ConfirmURL,
		CreatedAt:  stored.CreatedAt,
	}
}

// expectUpdate makes the store keep payment and apply the change it is given to it, as a repository does.
func (f *fixture) expectUpdate(payment *domain.Payment) {
	f.payments.EXPECT().Update(gomock.Any(), payment.Stored().ID, gomock.Any()).DoAndReturn(change(payment))
}

// change is a repository's Update of payment.
func change(
	payment *domain.Payment,
) func(context.Context, string, func(*domain.Payment) error) (*domain.Payment, error) {
	return func(_ context.Context, _ string, apply func(*domain.Payment) error) (*domain.Payment, error) {
		if err := apply(payment); err != nil {
			return nil, err
		}
		return payment, nil
	}
}
