//go:build integration

package app_test

import "testing"

// A page of a listed origin can check out: the browser is told that it may send the idempotency key, and lets the page
// read that an answer was replayed.
func TestNewServiceCORS(t *testing.T) {
	const origin = "https://store.example"
	s := newShop(t)
	s.config.Platform.HTTP.CORSAllowedOrigins = []string{origin}
	s.handler = newService(t, s.config, s.deps).Handler()

	preflight := send(s.handler, "OPTIONS", "/v1/checkout", "", map[string]string{
		"Origin":                         origin,
		"Access-Control-Request-Method":  "POST",
		"Access-Control-Request-Headers": "authorization,content-type,idempotency-key",
	})
	answer := send(s.handler, "GET", "/v1/products", "", map[string]string{"Origin": origin})

	if got := preflight.Header().Get("Access-Control-Allow-Origin"); got != origin {
		t.Errorf("preflight: Access-Control-Allow-Origin = %q, want %q", got, origin)
	}
	want := "X-Request-Id, Location, Retry-After, Idempotency-Replayed"
	if got := answer.Header().Get("Access-Control-Expose-Headers"); got != want {
		t.Errorf("Access-Control-Expose-Headers = %q, want %q", got, want)
	}
}
