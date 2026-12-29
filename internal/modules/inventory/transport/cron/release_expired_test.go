package cron_test

import (
	"bytes"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/transport/cron"
)

// ReleaseExpired runs every minute, logs how many reservations it released when there were any, and returns the use
// case's error.
func TestReleaseExpired(t *testing.T) {
	errStoreDown := errors.New("dial tcp: connection refused")
	tCases := []struct {
		name     string
		released int
		err      error
		wantLog  bool
	}{
		{name: "released reservations are logged", released: 3, wantLog: true},
		{name: "nothing released is not logged"},
		{name: "a failure is returned with what was released logged", released: 1, err: errStoreDown, wantLog: true},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			useCases := NewMockUseCases(gomock.NewController(t))
			useCases.EXPECT().ReleaseExpired(gomock.Any()).Return(tc.released, tc.err)
			logs := &bytes.Buffer{}
			job := cron.ReleaseExpired(useCases, slog.New(slog.NewJSONHandler(logs, nil)))

			err := job.Run(t.Context())

			if !errors.Is(err, tc.err) {
				t.Errorf("Run = %v, want %v", err, tc.err)
			}
			if logged := strings.Contains(logs.String(), "expired reservations released"); logged != tc.wantLog {
				t.Errorf("logs = %s, want a record %t", logs, tc.wantLog)
			}
			if job.Name != "inventory.release-expired" || job.Every != time.Minute {
				t.Errorf("job = %s every %v, want inventory.release-expired every minute", job.Name, job.Every)
			}
		})
	}
}
