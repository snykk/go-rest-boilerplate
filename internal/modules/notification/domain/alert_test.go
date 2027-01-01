package domain_test

import (
	"testing"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/modules/notification/domain"
)

// An alert is outdated once its product has been available for more than 24 hours.
func TestAlertOutdated(t *testing.T) {
	availableAt := time.Date(2027, 1, 1, 9, 0, 0, 0, time.UTC)
	tCases := []struct {
		name string
		now  time.Time
		want bool
	}{
		{name: "at once", now: availableAt},
		{name: "after 24 hours", now: availableAt.Add(24 * time.Hour)},
		{name: "after more than 24 hours", now: availableAt.Add(24*time.Hour + time.Second), want: true},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			if got := (domain.Alert{AvailableAt: availableAt}).Outdated(tc.now); got != tc.want {
				t.Errorf("Outdated = %t, want %t", got, tc.want)
			}
		})
	}
}
