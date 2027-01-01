package cron_test

import (
	"bytes"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/notification/transport/cron"
)

// SendStockAlerts runs every minute, logs how many emails it sent when there were any, and returns the use case's
// error.
func TestSendStockAlerts(t *testing.T) {
	tCases := []struct {
		name    string
		sent    int
		err     error
		wantLog string // "" means none
	}{
		{name: "sent alerts are logged", sent: 3, wantLog: `"msg":"stock alerts sent","count":3`},
		{name: "no alert sent is not logged"},
		{
			name:    "a failure is returned, and what was sent logged",
			sent:    1,
			err:     errors.New("dial tcp: connection refused"),
			wantLog: `"msg":"stock alerts sent","count":1`,
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			useCases := NewMockUseCases(gomock.NewController(t))
			useCases.EXPECT().SendStockAlerts(gomock.Any()).Return(tc.sent, tc.err)
			logs := &bytes.Buffer{}
			job := cron.SendStockAlerts(useCases, slog.New(slog.NewJSONHandler(logs, nil)))

			err := job.Run(t.Context())

			if !errors.Is(err, tc.err) {
				t.Errorf("Run = %v, want %v", err, tc.err)
			}
			if tc.wantLog == "" && logs.Len() > 0 || !strings.Contains(logs.String(), tc.wantLog) {
				t.Errorf("logs = %s, want a record with %q", logs, tc.wantLog)
			}
			if job.Name != "notification.stock-alerts" || job.Every != time.Minute {
				t.Errorf("job = %s every %v, want notification.stock-alerts every minute", job.Name, job.Every)
			}
		})
	}
}
