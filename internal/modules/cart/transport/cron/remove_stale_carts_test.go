package cron_test

import (
	"bytes"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/cart/transport/cron"
)

// RemoveStaleCarts runs every hour, logs how many carts it removed when there were any, and returns the use case's
// error.
func TestRemoveStaleCarts(t *testing.T) {
	tCases := []struct {
		name    string
		removed int
		err     error
		wantLog string // "" means none
	}{
		{name: "removed carts are logged", removed: 3, wantLog: `"msg":"stale carts removed","count":3`},
		{name: "no cart removed is not logged"},
		{name: "a failure is returned", err: errors.New("dial tcp: connection refused")},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			useCases := NewMockUseCases(gomock.NewController(t))
			useCases.EXPECT().RemoveStaleCarts(gomock.Any()).Return(tc.removed, tc.err)
			logs := &bytes.Buffer{}
			job := cron.RemoveStaleCarts(useCases, slog.New(slog.NewJSONHandler(logs, nil)))

			err := job.Run(t.Context())

			if !errors.Is(err, tc.err) {
				t.Errorf("Run = %v, want %v", err, tc.err)
			}
			if tc.wantLog == "" && logs.Len() > 0 || !strings.Contains(logs.String(), tc.wantLog) {
				t.Errorf("logs = %s, want a record with %q", logs, tc.wantLog)
			}
			if job.Name != "cart.cleanup" || job.Every != time.Hour {
				t.Errorf("job = %s every %v, want cart.cleanup every hour", job.Name, job.Every)
			}
		})
	}
}
