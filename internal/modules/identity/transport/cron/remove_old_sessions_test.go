package cron_test

import (
	"bytes"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/identity/transport/cron"
)

// RemoveOldSessions runs every hour, logs how many sessions it removed when there were any, also when it then failed,
// and returns the use case's error.
func TestRemoveOldSessions(t *testing.T) {
	errStoreDown := errors.New("dial tcp: connection refused")
	tCases := []struct {
		name    string
		removed int
		err     error
		wantLog string // "" means none
	}{
		{name: "removed sessions are logged", removed: 3, wantLog: `"msg":"old sessions removed","count":3`},
		{name: "no session removed is not logged"},
		{name: "a failure is returned", err: errStoreDown},
		{
			name:    "a failure halfway is returned, and what was removed is logged",
			removed: 1000,
			err:     errStoreDown,
			wantLog: `"msg":"old sessions removed","count":1000`,
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			useCases := NewMockUseCases(gomock.NewController(t))
			useCases.EXPECT().RemoveOldSessions(gomock.Any()).Return(tc.removed, tc.err)
			logs := &bytes.Buffer{}
			job := cron.RemoveOldSessions(useCases, slog.New(slog.NewJSONHandler(logs, nil)))

			err := job.Run(t.Context())

			if !errors.Is(err, tc.err) {
				t.Errorf("Run = %v, want %v", err, tc.err)
			}
			if tc.wantLog == "" && logs.Len() > 0 || !strings.Contains(logs.String(), tc.wantLog) {
				t.Errorf("logs = %s, want a record with %q", logs, tc.wantLog)
			}
			if job.Name != "identity.session-cleanup" || job.Every != time.Hour {
				t.Errorf("job = %s every %v, want identity.session-cleanup every hour", job.Name, job.Every)
			}
		})
	}
}
