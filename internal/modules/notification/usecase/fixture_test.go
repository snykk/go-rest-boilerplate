package usecase_test

import (
	"bytes"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/notification/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/notification/usecase"
)

const (
	eventID   = "event-1"
	orderID   = "order-1"
	accountID = "account-1"
)

// errDown is a dependency failing on its own.
var errDown = errors.New("dial tcp: connection refused")

// ada is the customer of the account.
var ada = domain.Customer{Name: "Ada", Email: "ada@example.com"}

var baseTime = time.Date(2027, 1, 1, 9, 0, 0, 0, time.UTC)

// fixedClock is always at baseTime.
type fixedClock struct{}

func (fixedClock) Now() time.Time { return baseTime }

// fixture is the notification use cases over mocks, at baseTime, with what they log.
type fixture struct {
	customers *MockCustomers
	products  *MockProducts
	mail      *MockMail
	inbox     *MockInbox
	alerts    *MockAlertRepository
	logs      *bytes.Buffer
	useCases  *usecase.NotificationUsecase
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	controller := gomock.NewController(t)
	f := &fixture{
		customers: NewMockCustomers(controller),
		products:  NewMockProducts(controller),
		mail:      NewMockMail(controller),
		inbox:     NewMockInbox(controller),
		alerts:    NewMockAlertRepository(controller),
		logs:      &bytes.Buffer{},
	}
	f.useCases = usecase.NewNotificationUsecase(usecase.Deps{
		Customers: f.customers,
		Products:  f.products,
		Mail:      f.mail,
		Inbox:     f.inbox,
		Alerts:    f.alerts,
		Clock:     fixedClock{},
		Log:       slog.New(slog.NewJSONHandler(f.logs, nil)),
	})
	return f
}

// expectCustomer makes the event new and the account ada's.
func (f *fixture) expectCustomer() {
	f.inbox.EXPECT().Handled(gomock.Any(), eventID).Return(false, nil)
	f.customers.EXPECT().Customer(gomock.Any(), accountID).Return(ada, nil)
}

// wantLogged fails the test unless the use case logged one warning with text, or nothing when text is empty. It never
// logs who the customer is.
func (f *fixture) wantLogged(t *testing.T, text string) {
	t.Helper()
	logs := f.logs.String()
	if text == "" && logs != "" {
		t.Errorf("logs = %s, want none", logs)
	}
	if text != "" && (!strings.Contains(logs, text) || !strings.Contains(logs, `"level":"WARN"`)) {
		t.Errorf("logs = %s, want a warning %q", logs, text)
	}
	if strings.Contains(logs, ada.Email) || strings.Contains(logs, ada.Name) {
		t.Errorf("logs = %s, want neither the name nor the address", logs)
	}
}
