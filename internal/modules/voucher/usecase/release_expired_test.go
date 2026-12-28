package usecase_test

import (
	"errors"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/domain"
)

// ReleaseExpired releases each expired hold whose order was not placed and counts it. One placed since it was listed is
// left alone, and one that fails does not stop the others.
func TestReleaseExpired(t *testing.T) {
	tCases := []struct {
		name    string
		mock    func(f *fixture)
		want    int
		wantErr error
	}{
		{
			name: "expired holds are released",
			mock: func(f *fixture) {
				f.holds.EXPECT().Expired(gomock.Any(), baseTime, 500).Return([]string{orderID}, nil)
				f.expectUpdate(holdIn(domain.StateHeld))
			},
			want: 1,
		},
		{
			name: "one placed in between is not",
			mock: func(f *fixture) {
				f.holds.EXPECT().Expired(gomock.Any(), baseTime, 500).Return([]string{orderID}, nil)
				f.expectUpdate(holdIn(domain.StateOrdered))
			},
		},
		{
			name: "one that fails does not stop the next",
			mock: func(f *fixture) {
				f.holds.EXPECT().Expired(gomock.Any(), baseTime, 500).Return([]string{"order-0", orderID}, nil)
				f.holds.EXPECT().Update(gomock.Any(), "order-0", gomock.Any()).Return(errStoreDown)
				f.expectUpdate(holdIn(domain.StateHeld))
			},
			want:    1,
			wantErr: errStoreDown,
		},
		{
			name: "a failure to list them passes through",
			mock: func(f *fixture) {
				f.holds.EXPECT().Expired(gomock.Any(), baseTime, 500).Return(nil, errStoreDown)
			},
			wantErr: errStoreDown,
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			tc.mock(f)

			got, err := f.holdUseCase.ReleaseExpired(t.Context())

			if got != tc.want || !errors.Is(err, tc.wantErr) {
				t.Errorf("ReleaseExpired = %d, %v, want %d, %v", got, err, tc.want, tc.wantErr)
			}
		})
	}
}
