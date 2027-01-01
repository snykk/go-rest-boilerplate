package usecase_test

import (
	"context"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/notification/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/notification/usecase"
)

// An event whose time was up once its email was sent is recorded all the same, within a limit of its own, so that the
// customer does not get the email twice.
func TestNotificationUsecaseRecordsSentEmail(t *testing.T) {
	f := newFixture(t)
	ctx, cancel := context.WithCancel(t.Context())
	f.expectCustomer()
	f.mail.EXPECT().OrderCancellation(gomock.Any(), ada, gomock.Any()).
		DoAndReturn(func(context.Context, domain.Customer, domain.CancelledOrder) error {
			cancel()
			return nil
		})
	f.inbox.EXPECT().Record(gomock.Any(), eventID).
		DoAndReturn(func(ctx context.Context, _ string) error {
			if _, limited := ctx.Deadline(); !limited {
				t.Error("Record has no deadline, want one")
			}
			return ctx.Err()
		})

	err := f.useCases.SendOrderCancellation(ctx, usecase.OrderCancelled{
		ID:        eventID,
		OrderID:   orderID,
		AccountID: accountID,
		Reason:    domain.ReasonCustomer,
	})

	if err != nil {
		t.Errorf("SendOrderCancellation = %v, want nil", err)
	}
}
