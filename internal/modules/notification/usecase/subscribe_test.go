package usecase_test

import (
	"errors"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/notification/domain"
)

// Subscribe stores an alert of the account for a product the store sells now, and refuses any other.
func TestSubscribe(t *testing.T) {
	sold := func(names map[string]string, err error) func(f *fixture) *gomock.Call {
		return func(f *fixture) *gomock.Call {
			return f.products.EXPECT().Names(gomock.Any(), []string{"mug"}).Return(names, err)
		}
	}
	stored := func(err error) func(f *fixture) {
		return func(f *fixture) {
			sold(map[string]string{"mug": "Mug"}, nil)(f)
			f.alerts.EXPECT().Create(gomock.Any(), domain.Alert{
				AccountID: accountID,
				ProductID: "mug",
				CreatedAt: baseTime,
			}).Return(err)
		}
	}
	tCases := []struct {
		name string
		mock func(f *fixture)
		want error
	}{
		{name: "a product the store sells", mock: stored(nil)},
		{
			name: "a product the store does not sell",
			mock: func(f *fixture) { sold(nil, nil)(f) },
			want: domain.ErrProductNotFound,
		},
		{name: "a catalog that fails", mock: func(f *fixture) { sold(nil, errDown)(f) }, want: errDown},
		{name: "a store that fails", mock: stored(errDown), want: errDown},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			tc.mock(f)

			if err := f.useCases.Subscribe(t.Context(), accountID, "mug"); !errors.Is(err, tc.want) {
				t.Errorf("Subscribe = %v, want %v", err, tc.want)
			}
		})
	}
}
