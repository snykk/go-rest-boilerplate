package usecase_test

import (
	"errors"
	"testing"
	"time"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/report/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/report/usecase"
)

// A sale counts one order and its revenue on the day it happened in UTC, once however often the event comes.
func TestRecordSale(t *testing.T) {
	first, second := time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC), time.Date(2026, 12, 29, 0, 0, 0, 0, time.UTC)
	tCases := []struct {
		name string
		at   time.Time
		want time.Time
	}{
		{name: "at the end of a day", at: second.Add(-time.Millisecond), want: first},
		{name: "at the start of the next", at: second.In(time.FixedZone("EST", -5*60*60)), want: second},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			gomock.InOrder(
				f.inbox.EXPECT().Seen(gomock.Any(), "event-1").Return(false, nil),
				f.sales.EXPECT().Add(gomock.Any(), domain.DailySales{
					Day:      tc.want,
					Currency: "USD",
					Orders:   1,
					Revenue:  2250,
				}).Return(nil),
				f.inbox.EXPECT().Seen(gomock.Any(), "event-1").Return(true, nil),
			)

			sale := usecase.Entry{EventID: "event-1", At: tc.at, Amount: 2250, Currency: "USD"}
			for range 2 {
				if err := f.useCase.RecordSale(t.Context(), sale); err != nil {
					t.Errorf("RecordSale = %v, want nil", err)
				}
			}
		})
	}
}

// A sale that cannot be remembered or counted is an error, so its event comes again.
func TestRecordSaleStoreDown(t *testing.T) {
	for name, mock := range map[string]func(f *fixture){
		"the inbox": func(f *fixture) { f.inbox.EXPECT().Seen(gomock.Any(), gomock.Any()).Return(false, errStoreDown) },
		"the sales": func(f *fixture) {
			f.inbox.EXPECT().Seen(gomock.Any(), gomock.Any()).Return(false, nil)
			f.sales.EXPECT().Add(gomock.Any(), gomock.Any()).Return(errStoreDown)
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			mock(f)

			if err := f.useCase.RecordSale(t.Context(), usecase.Entry{}); !errors.Is(err, errStoreDown) {
				t.Errorf("RecordSale = %v, want %v", err, errStoreDown)
			}
		})
	}
}
