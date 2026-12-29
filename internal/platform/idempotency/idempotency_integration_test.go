//go:build integration

package idempotency_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

const (
	alice = "0190d3a4-0000-7000-8000-00000000a11c"
	bob   = "0190d3a4-0000-7000-8000-000000000b0b"
)

// exchange is a request a case sends and the response it wants: a problem with the code wantCode, or, when
// wantCode is empty, the answer of the handler's run wantRun, replayed when wantReplay is set.
type exchange struct {
	request    request
	wantStatus int
	wantCode   string
	wantRun    int64
	wantReplay bool
}

// requestWith returns Alice's checkout with a key and a body, changed by change.
func requestWith(change func(r *request)) request {
	req := request{
		caller: alice,
		path:   checkout,
		key:    "c0ffee00-checkout-1",
		body:   `{"cart_id":"0190d3a4-0000-7000-8000-0000000ca127"}`,
	}
	if change != nil {
		change(&req)
	}
	return req
}

// ran wants the handler's run run to answer req with status.
func ran(req request, status int, run int64) exchange {
	return exchange{
		request:    req,
		wantStatus: status,
		wantRun:    run,
	}
}

// replayed wants req answered with the stored response of the handler's run run, which answered status.
func replayed(req request, status int, run int64) exchange {
	return exchange{
		request:    req,
		wantStatus: status,
		wantRun:    run,
		wantReplay: true,
	}
}

// refused wants req answered with a problem of status and code.
func refused(req request, status int, code string) exchange {
	return exchange{
		request:    req,
		wantStatus: status,
		wantCode:   code,
	}
}

// Middleware runs the handler once per caller, route and Idempotency-Key, and answers a repeat with the stored
// status, Content-Type and body of a 2xx or 4xx and Idempotency-Replayed: true, counting it in
// idempotency_replays_total; it stores the response even when the client has gone. It refuses a missing or
// invalid key, a key reused with another request, a repeat while the first request runs, and a request without a
// caller. A 5xx, a panic or a response over 1 MiB is not stored, so a repeat runs again. A response is stored
// though its lock expired while it ran, unless a repeat took the key meanwhile, whose record it leaves as it is.
// While Redis fails it answers 503 unavailable without running the handler, and a response it cannot store
// still goes out.
func TestIdempotency(t *testing.T) {
	first := requestWith(nil)
	tCases := []struct {
		name        string
		answer      answer
		shortLock   bool
		closed      bool
		exchanges   []exchange
		wantRuns    int64
		wantReplays int64
		wantWarns   []string
		wantState   state
	}{
		{
			name:   "a request without a key is refused",
			answer: answer{status: http.StatusCreated},
			exchanges: []exchange{
				refused(requestWith(func(r *request) { r.key = "" }),
					http.StatusBadRequest, "idempotency_key_required"),
			},
			wantState: stateEmpty,
		},
		{
			name:   "a key of 65 characters is refused",
			answer: answer{status: http.StatusCreated},
			exchanges: []exchange{
				refused(requestWith(func(r *request) { r.key = strings.Repeat("k", 65) }),
					http.StatusBadRequest, "invalid_idempotency_key"),
			},
			wantState: stateEmpty,
		},
		{
			name:   "a key with a control character is refused",
			answer: answer{status: http.StatusCreated},
			exchanges: []exchange{
				refused(requestWith(func(r *request) { r.key = "order\x01key" }),
					http.StatusBadRequest, "invalid_idempotency_key"),
			},
			wantState: stateEmpty,
		},
		{
			name:   "a key of 64 characters is accepted",
			answer: answer{status: http.StatusCreated},
			exchanges: []exchange{
				ran(requestWith(func(r *request) { r.key = strings.Repeat("k", 64) }), http.StatusCreated, 1),
			},
			wantRuns:  1,
			wantState: stateKept,
		},
		{
			name:      "a first request runs the handler once",
			answer:    answer{status: http.StatusCreated},
			exchanges: []exchange{ran(first, http.StatusCreated, 1)},
			wantRuns:  1,
			wantState: stateKept,
		},
		{
			name:   "a repeat after a 201 gets the stored response",
			answer: answer{status: http.StatusCreated},
			exchanges: []exchange{
				ran(first, http.StatusCreated, 1),
				replayed(first, http.StatusCreated, 1),
			},
			wantRuns:    1,
			wantReplays: 1,
			wantState:   stateKept,
		},
		{
			name:   "a repeat with another body is refused",
			answer: answer{status: http.StatusCreated},
			exchanges: []exchange{
				ran(first, http.StatusCreated, 1),
				refused(requestWith(func(r *request) { r.body = `{"cart_id":"another"}` }),
					http.StatusUnprocessableEntity, "idempotency_key_reused"),
			},
			wantRuns:  1,
			wantState: stateKept,
		},
		{
			name:   "a repeat on another path of the route is refused",
			answer: answer{status: http.StatusCreated},
			exchanges: []exchange{
				ran(requestWith(func(r *request) { r.path = payment7 }), http.StatusCreated, 1),
				refused(requestWith(func(r *request) { r.path = payment8 }),
					http.StatusUnprocessableEntity, "idempotency_key_reused"),
			},
			wantRuns:  1,
			wantState: stateKept,
		},
		{
			name:   "a repeat while the first still runs is refused",
			answer: answer{status: http.StatusCreated, block: true},
			exchanges: []exchange{
				ran(first, http.StatusCreated, 1),
				refused(first, http.StatusConflict, "idempotency_key_in_use"),
			},
			wantRuns:  1,
			wantState: stateKept,
		},
		{
			name:   "a 500 is not stored, so a repeat runs the handler again",
			answer: answer{status: http.StatusInternalServerError},
			exchanges: []exchange{
				ran(first, http.StatusInternalServerError, 1),
				ran(first, http.StatusInternalServerError, 2),
			},
			wantRuns:  2,
			wantState: stateEmpty,
		},
		{
			name:   "a panic is not stored, so a repeat runs the handler again",
			answer: answer{status: http.StatusCreated, panics: true},
			exchanges: []exchange{
				refused(first, http.StatusInternalServerError, "internal"),
				refused(first, http.StatusInternalServerError, "internal"),
			},
			wantRuns:  2,
			wantState: stateEmpty,
		},
		{
			name:   "a response is stored though its client has gone",
			answer: answer{status: http.StatusCreated, disconnect: true},
			exchanges: []exchange{
				ran(first, http.StatusCreated, 1),
				replayed(first, http.StatusCreated, 1),
			},
			wantRuns:    1,
			wantReplays: 1,
			wantState:   stateKept,
		},
		{
			name:      "a response is stored though its lock expired while it ran",
			answer:    answer{status: http.StatusCreated, outlive: true},
			shortLock: true,
			exchanges: []exchange{
				ran(first, http.StatusCreated, 1),
				replayed(first, http.StatusCreated, 1),
			},
			wantRuns:    1,
			wantReplays: 1,
			wantState:   stateKept,
		},
		{
			name:      "a repeat that took the key after the lock expired keeps its record",
			answer:    answer{status: http.StatusCreated, outlive: true, retake: true},
			shortLock: true,
			exchanges: []exchange{
				ran(first, http.StatusCreated, 1),
				replayed(first, http.StatusCreated, 2),
			},
			wantRuns:    2,
			wantReplays: 1,
			wantWarns:   []string{"idempotency lock expired"},
			wantState:   stateKept,
		},
		{
			name:   "a 422 is replayed, not run again",
			answer: answer{status: http.StatusUnprocessableEntity},
			exchanges: []exchange{
				ran(first, http.StatusUnprocessableEntity, 1),
				replayed(first, http.StatusUnprocessableEntity, 1),
			},
			wantRuns:    1,
			wantReplays: 1,
			wantState:   stateKept,
		},
		{
			name:   "the same key from two callers runs for both",
			answer: answer{status: http.StatusCreated},
			exchanges: []exchange{
				ran(first, http.StatusCreated, 1),
				ran(requestWith(func(r *request) { r.caller = bob }), http.StatusCreated, 2),
			},
			wantRuns:  2,
			wantState: stateKept,
		},
		{
			name:   "the same key on two routes runs for both",
			answer: answer{status: http.StatusCreated},
			exchanges: []exchange{
				ran(first, http.StatusCreated, 1),
				ran(requestWith(func(r *request) { r.path = payment7 }), http.StatusCreated, 2),
			},
			wantRuns:  2,
			wantState: stateKept,
		},
		{
			name:   "a request without a caller is refused",
			answer: answer{status: http.StatusCreated},
			exchanges: []exchange{
				refused(requestWith(func(r *request) { r.caller = "" }), http.StatusUnauthorized, "unauthenticated"),
			},
			wantState: stateEmpty,
		},
		{
			name:      "a request while Redis is down answers 503 and does not run",
			answer:    answer{status: http.StatusCreated},
			closed:    true,
			exchanges: []exchange{refused(first, http.StatusServiceUnavailable, "unavailable")},
			wantState: stateEmpty,
		},
		{
			name:   "a response over 1 MiB is not stored, so a repeat runs the handler again",
			answer: answer{status: http.StatusCreated, large: true},
			exchanges: []exchange{
				ran(first, http.StatusCreated, 1),
				ran(first, http.StatusCreated, 2),
			},
			wantRuns: 2,
			wantWarns: []string{
				"idempotency response too large to store",
				"idempotency response too large to store",
			},
			wantState: stateEmpty,
		},
		{
			name:      "a response that cannot be stored still goes out",
			answer:    answer{status: http.StatusCreated, closeDuring: true},
			exchanges: []exchange{ran(first, http.StatusCreated, 1)},
			wantRuns:  1,
			wantWarns: []string{"idempotency response not stored"},
			wantState: stateLocked,
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := settings()
			if tc.shortLock {
				cfg.LockTTL = shortLockTTL
			}
			f := newFixture(t, tc.answer, cfg)
			if tc.closed {
				_ = f.client.Close()
			}
			requests := make([]request, len(tc.exchanges))
			for n, sent := range tc.exchanges {
				requests[n] = sent.request
			}

			responses := f.sendAll(t, requests)

			for n, want := range tc.exchanges {
				checkResponse(t, n+1, responses[n], want, tc.answer.large)
			}
			if got := f.runs.Load(); got != tc.wantRuns {
				t.Errorf("handler ran %d times, want %d", got, tc.wantRuns)
			}
			if got := f.replays(t); got != tc.wantReplays {
				t.Errorf("idempotency_replays_total = %d, want %d", got, tc.wantReplays)
			}
			if got := f.warnings(t); !slices.Equal(got, tc.wantWarns) {
				t.Errorf("WARN records = %q, want %q", got, tc.wantWarns)
			}
			f.checkState(t, tc.wantState, tc.exchanges[0].request)
		})
	}
}

// checkResponse fails the test when got, the response to the n-th request, is not what want wants. The
// handler's answers carry a body of 1 MiB and a byte when large is set.
func checkResponse(t *testing.T, n int, got *httptest.ResponseRecorder, want exchange, large bool) {
	t.Helper()
	if got.Code != want.wantStatus {
		t.Errorf("request %d: status = %d, want %d; body %q", n, got.Code, want.wantStatus, got.Body)
		return
	}
	replay := got.Header().Get("Idempotency-Replayed")
	if want.wantCode != "" {
		if code := problemCode(t, got); code != want.wantCode {
			t.Errorf("request %d: code = %q, want %q", n, code, want.wantCode)
		}
		if replay != "" {
			t.Errorf("request %d: Idempotency-Replayed = %q, want none on a problem", n, replay)
		}
		return
	}

	wantReplay, wantLocation := "", fmt.Sprintf("/v1/orders/%d", want.wantRun)
	if want.wantReplay {
		wantReplay, wantLocation = "true", ""
	}
	if replay != wantReplay {
		t.Errorf("request %d: Idempotency-Replayed = %q, want %q", n, replay, wantReplay)
	}
	if location := got.Header().Get("Location"); location != wantLocation {
		t.Errorf("request %d: Location = %q, want %q", n, location, wantLocation)
	}
	if contentType := got.Header().Get("Content-Type"); contentType != "application/json" {
		t.Errorf("request %d: Content-Type = %q, want application/json", n, contentType)
	}
	if large {
		if got.Body.Len() != largeBody {
			t.Errorf("request %d: body of %d bytes, want %d", n, got.Body.Len(), largeBody)
		}
		return
	}
	if wantBody := fmt.Sprintf(`{"run":%d,"echo":%q}`, want.wantRun, want.request.body); got.Body.String() != wantBody {
		t.Errorf("request %d: body = %s, want %s", n, got.Body, wantBody)
	}
}
