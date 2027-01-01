package app

import (
	"net/http"

	"github.com/rs/cors"

	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
	"github.com/snykk/go-rest-boilerplate/internal/platform/requestid"
)

// corsPolicy answers preflight requests and adds CORS headers for the listed origins; "*" allows every origin. It allows
// what httpserver.CORS does and what a store's page on another origin needs besides: browsers may also send
// Idempotency-Key, which a checkout and a payment require, and may also read Retry-After and Idempotency-Replayed.
// Credentials are never allowed.
func corsPolicy(origins []string) httpserver.Middleware {
	policy := cors.New(cors.Options{
		AllowedOrigins: origins,
		AllowedMethods: []string{
			http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodOptions,
		},
		AllowedHeaders: []string{
			"Content-Type", "Authorization", requestid.Header, "traceparent", "tracestate", "baggage", "Idempotency-Key",
		},
		ExposedHeaders: []string{requestid.Header, "Location", "Retry-After", "Idempotency-Replayed"},
		MaxAge:         600,
	})
	return policy.Handler
}
