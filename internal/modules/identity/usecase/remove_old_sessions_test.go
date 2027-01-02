package usecase_test

import (
	"errors"
	"testing"
	"time"

	"go.uber.org/mock/gomock"
)

// RemoveOldSessions removes the sessions that expired more than 7 days ago in batches of 1,000, until the store removes
// fewer, fails, or has removed 100 batches, and returns how many were removed in all.
func TestRemoveOldSessions(t *testing.T) {
	before := baseTime.Add(-7 * 24 * time.Hour)
	tCases := []struct {
		name    string
		mock    func(f *fixture)
		want    int
		wantErr error
	}{
		{
			name: "a batch that is not full is the last",
			mock: func(f *fixture) {
				gomock.InOrder(
					f.store.sessions.EXPECT().RemoveExpired(gomock.Any(), before, 1000).Return(1000, nil).Times(2),
					f.store.sessions.EXPECT().RemoveExpired(gomock.Any(), before, 1000).Return(7, nil),
				)
			},
			want: 2007,
		},
		{
			name: "no old session is no error",
			mock: func(f *fixture) {
				f.store.sessions.EXPECT().RemoveExpired(gomock.Any(), before, 1000).Return(0, nil)
			},
		},
		{
			name: "a backlog is left to the next run after 100 batches",
			mock: func(f *fixture) {
				f.store.sessions.EXPECT().RemoveExpired(gomock.Any(), before, 1000).Return(1000, nil).Times(100)
			},
			want: 100_000,
		},
		{
			name: "a store that fails halfway ends the call with what was removed before",
			mock: func(f *fixture) {
				gomock.InOrder(
					f.store.sessions.EXPECT().RemoveExpired(gomock.Any(), before, 1000).Return(1000, nil),
					f.store.sessions.EXPECT().RemoveExpired(gomock.Any(), before, 1000).Return(0, errStoreDown),
				)
			},
			want:    1000,
			wantErr: errStoreDown,
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			tc.mock(f)

			removed, err := f.useCase.RemoveOldSessions(t.Context())

			if removed != tc.want || !errors.Is(err, tc.wantErr) {
				t.Errorf("RemoveOldSessions = %d, %v; want %d, %v", removed, err, tc.want, tc.wantErr)
			}
		})
	}
}
