package app

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
)

const storeOrigin = "https://store.example"

// preflight asks middleware whether a page of origin may send a request with the method and the headers, lowercase and
// sorted as browsers send them, and returns the answer's headers.
func preflight(middleware httpserver.Middleware, origin, method, headers string) http.Header {
	request := httptest.NewRequest("OPTIONS", "/v1/checkout", nil)
	request.Header.Set("Origin", origin)
	request.Header.Set("Access-Control-Request-Method", method)
	if headers != "" {
		request.Header.Set("Access-Control-Request-Headers", headers)
	}
	recorder := httptest.NewRecorder()
	middleware(http.NotFoundHandler()).ServeHTTP(recorder, request)
	return recorder.Header()
}

// exposed returns the headers of an answer through middleware that a page of the store's origin may read.
func exposed(middleware httpserver.Middleware) []string {
	request := httptest.NewRequest("GET", "/v1/products", nil)
	request.Header.Set("Origin", storeOrigin)
	recorder := httptest.NewRecorder()
	middleware(http.NotFoundHandler()).ServeHTTP(recorder, request)
	return strings.Split(recorder.Header().Get("Access-Control-Expose-Headers"), ", ")
}

// A page of a listed origin may send an idempotency key, and no header outside the list. Another origin may nothing.
func TestCORSPolicy(t *testing.T) {
	tCases := []struct {
		name    string
		origin  string
		headers string
		want    string
	}{
		{
			name:    "a checkout from a listed origin",
			origin:  storeOrigin,
			headers: "authorization,content-type,idempotency-key",
			want:    storeOrigin,
		},
		{name: "a checkout from another origin", origin: "https://evil.example", headers: "idempotency-key"},
		{name: "a header outside the list", origin: storeOrigin, headers: "idempotency-key,x-internal"},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			got := preflight(corsPolicy([]string{storeOrigin}), tc.origin, "POST", tc.headers)

			if allowed := got.Get("Access-Control-Allow-Origin"); allowed != tc.want {
				t.Errorf("Access-Control-Allow-Origin = %q, want %q", allowed, tc.want)
			}
		})
	}
}

// The policy answers a preflight as httpserver.CORS does for every method and header that one allows, and exposes what
// it exposes and the headers of the rate limit and of a replayed answer.
func TestCORSPolicyKeepsPlatform(t *testing.T) {
	platform, policy := httpserver.CORS([]string{storeOrigin}), corsPolicy([]string{storeOrigin})
	for _, method := range []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS", "TRACE"} {
		for _, header := range []string{
			"", "authorization", "baggage", "content-type", "traceparent", "tracestate", "x-request-id", "x-internal",
		} {
			got, want := preflight(policy, storeOrigin, method, header), preflight(platform, storeOrigin, method, header)
			for _, answer := range []string{
				"Access-Control-Allow-Origin", "Access-Control-Allow-Methods", "Access-Control-Allow-Headers",
				"Access-Control-Allow-Credentials", "Access-Control-Max-Age",
			} {
				if got.Get(answer) != want.Get(answer) {
					t.Errorf("%s with %q: %s = %q, want %q", method, header, answer, got.Get(answer), want.Get(answer))
				}
			}
		}
	}

	want := append(exposed(platform), "Retry-After", "Idempotency-Replayed")
	if got := exposed(policy); !slices.Equal(got, want) {
		t.Errorf("exposed headers = %v, want %v", got, want)
	}
}
