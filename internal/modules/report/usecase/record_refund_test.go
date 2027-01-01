package usecase_test

import (
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/report/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/report/usecase"
)

// A refund counts what went back on the day it did, and no order, once however often the event comes.
func TestRecordRefund(t *testing.T) {
	f := newFixture(t)
	gomock.InOrder(
		f.inbox.EXPECT().Seen(gomock.Any(), "event-1").Return(false, nil),
		f.sales.EXPECT().Add(gomock.Any(), domain.DailySales{
			Day:      domain.DayOf(baseTime),
			Currency: "USD",
			Refunds:  2250,
		}).Return(nil),
		f.inbox.EXPECT().Seen(gomock.Any(), "event-1").Return(true, nil),
	)

	refund := usecase.Entry{EventID: "event-1", At: baseTime, Amount: 2250, Currency: "USD"}
	for range 2 {
		if err := f.useCase.RecordRefund(t.Context(), refund); err != nil {
			t.Errorf("RecordRefund = %v, want nil", err)
		}
	}
}
