package cron_test

import (
	"bytes"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/transport/cron"
	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/usecase"
)

// ReconcilePayments runs every minute, logs how many payments it settled when there were any, and returns the use
// case's error.
func TestReconcilePayments(t *testing.T) {
	errStoreDown := errors.New("dial tcp: connection refused")
	tCases := []struct {
		name       string
		reconciled usecase.Reconciled
		err        error
		wantLog    string // "" means none
	}{
		{
			name:       "settled payments are logged",
			reconciled: usecase.Reconciled{Succeeded: 2, Failed: 1},
			wantLog:    `"msg":"payments reconciled","succeeded":2,"failed":1`,
		},
		{name: "nothing settled is not logged"},
		{
			name:       "a failure is returned with what was settled logged",
			reconciled: usecase.Reconciled{Failed: 1},
			err:        errStoreDown,
			wantLog:    `"succeeded":0,"failed":1`,
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			useCases := NewMockUseCases(gomock.NewController(t))
			useCases.EXPECT().ReconcilePayments(gomock.Any()).Return(tc.reconciled, tc.err)
			logs := &bytes.Buffer{}
			job := cron.ReconcilePayments(useCases, slog.New(slog.NewJSONHandler(logs, nil)))

			err := job.Run(t.Context())

			if !errors.Is(err, tc.err) {
				t.Errorf("Run = %v, want %v", err, tc.err)
			}
			if tc.wantLog == "" && logs.Len() > 0 || !strings.Contains(logs.String(), tc.wantLog) {
				t.Errorf("logs = %s, want a record with %q", logs, tc.wantLog)
			}
			if job.Name != "payment.reconcile" || job.Every != time.Minute {
				t.Errorf("job = %s every %v, want payment.reconcile every minute", job.Name, job.Every)
			}
		})
	}
}
