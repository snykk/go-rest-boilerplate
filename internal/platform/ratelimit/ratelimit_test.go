package ratelimit_test

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"

	"github.com/snykk/go-rest-boilerplate/internal/platform/auth"
	"github.com/snykk/go-rest-boilerplate/internal/platform/ratelimit"
)

// requestFrom returns a request from peer, the address and port of the connection, forwarded for forwarded
// when it is not empty, and made by caller when caller's ID is not empty.
func requestFrom(peer, forwarded string, caller auth.Principal) *http.Request {
	r := httptest.NewRequest(http.MethodPost, "/v1/checkout", nil)
	r.RemoteAddr = peer
	if forwarded != "" {
		r.Header.Set("X-Forwarded-For", forwarded)
	}
	if caller.ID != "" {
		r = r.WithContext(auth.WithPrincipal(r.Context(), caller))
	}
	return r
}

// ByIP keys a request by its client's address, as httpserver.ClientIP finds it with the trusted proxies.
func TestByIP(t *testing.T) {
	trusted := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}
	tCases := []struct {
		name      string
		peer      string
		forwarded string
		want      string
	}{
		{
			name: "a direct client is keyed by its address",
			peer: "192.0.2.7:51000",
			want: "ip:192.0.2.7",
		},
		{
			name:      "a client behind a trusted proxy is keyed by the forwarded address",
			peer:      "10.0.0.2:51000",
			forwarded: "198.51.100.9",
			want:      "ip:198.51.100.9",
		},
		{
			name:      "a forwarded address from an untrusted peer is ignored",
			peer:      "192.0.2.7:51000",
			forwarded: "198.51.100.9",
			want:      "ip:192.0.2.7",
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			got := ratelimit.ByIP(trusted)(requestFrom(tc.peer, tc.forwarded, auth.Principal{}))

			if got != tc.want {
				t.Errorf("ByIP = %q, want %q", got, tc.want)
			}
		})
	}
}

// ByCaller keys a request by its principal's ID, and a request without a principal by the address of its
// connection, whatever X-Forwarded-For says.
func TestByCaller(t *testing.T) {
	tCases := []struct {
		name   string
		caller auth.Principal
		want   string
	}{
		{
			name:   "a caller is keyed by its ID",
			caller: auth.Principal{ID: "0190d3a4-0000-7000-8000-000000000001"},
			want:   "caller:0190d3a4-0000-7000-8000-000000000001",
		},
		{
			name: "a request without a caller is keyed by its connection's address",
			want: "ip:192.0.2.7",
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			got := ratelimit.ByCaller()(requestFrom("192.0.2.7:51000", "198.51.100.9", tc.caller))

			if got != tc.want {
				t.Errorf("ByCaller = %q, want %q", got, tc.want)
			}
		})
	}
}
