package lease_test

import (
	"os"
	"regexp"
	"testing"

	"github.com/snykk/go-rest-boilerplate/internal/platform/lease"
)

// NewHolder returns the host's name, a hyphen and 8 random hexadecimal characters, different on every call.
func TestNewHolder(t *testing.T) {
	hostname, err := os.Hostname()
	if err != nil {
		t.Fatalf("Hostname = %v", err)
	}
	shape := regexp.MustCompile(`^` + regexp.QuoteMeta(hostname) + `-[0-9a-f]{8}$`)
	seen := map[string]bool{}

	for range 100 {
		holder, err := lease.NewHolder()

		if err != nil {
			t.Fatalf("NewHolder = %v, want no error", err)
		}
		if !shape.MatchString(holder) {
			t.Fatalf("NewHolder = %q, want %q, a hyphen and 8 hexadecimal characters", holder, hostname)
		}
		if seen[holder] {
			t.Fatalf("NewHolder = %q twice", holder)
		}
		seen[holder] = true
	}
}
