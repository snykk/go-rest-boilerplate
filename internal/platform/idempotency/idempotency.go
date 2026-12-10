// Package idempotency makes a retried POST safe. A client sends a request with an Idempotency-Key header; the
// first request with a key runs, and its response is kept in Redis and answered to every repeat of the key, so a
// client that lost a response can send the request again without it taking effect twice.
//
// A key belongs to its caller and route: the record of a key is the Redis key
// idempotency:<subject>:<pattern>:<SHA-256 of the key>, with the principal's ID and the ServeMux pattern the
// request matched. The record holds a SHA-256 of the request's method, path and body, so a key sent again with
// another request is refused. Middleware needs Redis 7 or newer, for SET with both NX and GET.
package idempotency

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	goredis "github.com/redis/go-redis/v9"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/metric"

	"github.com/snykk/go-rest-boilerplate/internal/platform/auth"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
	"github.com/snykk/go-rest-boilerplate/internal/platform/id"
)

const (
	// keyHeader is the request header that carries the idempotency key.
	keyHeader = "Idempotency-Key"
	// replayedHeader marks a response replayed from a record.
	replayedHeader = "Idempotency-Replayed"
	// maxKeyLength is the longest key accepted, in characters.
	maxKeyLength = 64
	// maxStoredBody is the largest response body kept, in bytes.
	maxStoredBody = 1 << 20
	// redisTimeout bounds each Redis call of a request.
	redisTimeout = 500 * time.Millisecond
	// instrumentationName is the instrumentation scope of the middleware's metrics.
	instrumentationName = "github.com/snykk/go-rest-boilerplate/internal/platform/idempotency"
)

// storeScript sets the record KEYS[1] to ARGV[2], kept for ARGV[3] milliseconds, and returns 1 when the record
// still is ARGV[1], the lock of the request storing it, or is gone because that lock expired. When another
// request's record is there it returns 0 and changes nothing.
var storeScript = goredis.NewScript(`
local held = redis.call("GET", KEYS[1])
if held and held ~= ARGV[1] then
	return 0
end
redis.call("SET", KEYS[1], ARGV[2], "PX", ARGV[3])
return 1
`)

// releaseScript deletes the record KEYS[1] and returns 1 when it still is ARGV[1], the lock of the request
// releasing it. Otherwise it returns 0 and changes nothing.
var releaseScript = goredis.NewScript(`
if redis.call("GET", KEYS[1]) ~= ARGV[1] then
	return 0
end
redis.call("DEL", KEYS[1])
return 1
`)

// record is what Redis holds for a key: the hash of the request that holds it and, while that request runs, the
// token of its lock; once it answered, the status, Content-Type and body of its response.
type record struct {
	Hash        string `json:"hash"`
	Token       string `json:"token,omitempty"`
	Status      int    `json:"status,omitempty"`
	ContentType string `json:"content_type,omitempty"`
	Body        []byte `json:"body,omitempty"`
}

// Middleware lets a request take effect at most once per caller, route and Idempotency-Key header. It runs after
// auth.Authenticate, on the routes of an httpserver.Router, so a request carries its principal and its ServeMux
// pattern (r.Pattern).
//
// It answers a problem, and next does not run, when the request:
//   - carries no principal: 401 unauthenticated;
//   - has no Idempotency-Key: 400 idempotency_key_required;
//   - has a key longer than 64 characters, or with a character outside printable ASCII (space to tilde): 400
//     invalid_idempotency_key;
//   - has a body that cannot be read: 413 body_too_large past an http.MaxBytesReader limit, else 400
//     malformed_json;
//   - repeats a key sent with another method, path or body: 422 idempotency_key_reused;
//   - repeats a key whose first request still runs: 409 idempotency_key_in_use;
//   - meets a Redis that fails or does not answer within 500ms: 503 unavailable, with the error recorded through
//     httpserver.RecordError, so a request never runs unprotected.
//
// The first request with a key locks it for cfg.LockTTL and runs next with its body restored. When next answers
// 2xx or 4xx with a body of 1 MiB or less, the status, Content-Type and body are kept for cfg.TTL, and each repeat
// of the key gets them with Idempotency-Replayed: true and no other header of the first response, and is counted
// in the counter idempotency_replays_total of meterProvider. Any other status, a larger body, which is logged at
// WARN as "idempotency response too large to store", or a panic in next deletes the record, so a repeat runs
// again.
//
// Keeping or deleting the record follows the response, even when the client has gone, and has 500ms. When it
// fails, it is logged through log at WARN, as "idempotency response not stored" or "idempotency key release
// failed", with error and error_stack, and the record expires cfg.LockTTL after the request began.
//
// Nothing bounds next by cfg.LockTTL, so next may answer after its lock expired. A response that may be replayed
// is then kept as above while the key has no record, so a later repeat is replayed, not run. When a repeat took
// the key meanwhile, its record, running or kept, is left as it is, and "idempotency lock expired" is logged at
// WARN; a response that would delete the record finds its lock gone, deletes nothing and logs the same.
//
// Middleware panics when cfg.TTL or cfg.LockTTL is under a millisecond.
func Middleware(client *goredis.Client, cfg Config, log *slog.Logger,
	meterProvider metric.MeterProvider) httpserver.Middleware {
	if cfg.TTL < time.Millisecond || cfg.LockTTL < time.Millisecond {
		panic("idempotency: TTL and LockTTL must be a millisecond or more")
	}

	replays, err := meterProvider.Meter(instrumentationName).Int64Counter("idempotency_replays_total",
		metric.WithDescription("Responses replayed to a repeated idempotency key."),
		metric.WithUnit("{response}"))
	if err != nil {
		otel.Handle(err)
	}
	k := &keeper{
		client:  client,
		cfg:     cfg,
		log:     log,
		replays: replays,
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			k.serve(w, r, next)
		})
	}
}

// keeper keeps the records of one Middleware.
type keeper struct {
	client  *goredis.Client
	cfg     Config
	log     *slog.Logger
	replays metric.Int64Counter
}

// serve runs next for the first request with a key, replays the response kept for a repeat, and refuses the
// rest, as Middleware describes.
func (k *keeper) serve(w http.ResponseWriter, r *http.Request, next http.Handler) {
	principal, ok := auth.PrincipalFrom(r.Context())
	if !ok {
		refuse(w, r, http.StatusUnauthorized, "unauthenticated", "the request needs valid credentials")
		return
	}
	key := r.Header.Get(keyHeader)
	if key == "" {
		refuse(w, r, http.StatusBadRequest, "idempotency_key_required", "the request needs an Idempotency-Key header")
		return
	}
	if !validKey(key) {
		refuse(w, r, http.StatusBadRequest, "invalid_idempotency_key",
			"the Idempotency-Key header must be 1 to 64 printable ASCII characters")
		return
	}

	body, err := io.ReadAll(r.Body)
	if err != nil {
		httpserver.WriteProblem(w, r, unreadable(err))
		return
	}
	r.Body = io.NopCloser(bytes.NewReader(body))

	h := holdOf(recordName(principal.ID, r.Pattern, key), requestHash(r.Method, r.URL.Path, body))
	stored, found, err := k.claim(r.Context(), h)
	switch {
	case err != nil:
		httpserver.RecordError(r, k.log, err)
		refuse(w, r, http.StatusServiceUnavailable, "unavailable",
			"the request cannot be made safely now; retry it later with the same Idempotency-Key")
	case !found:
		k.run(w, r, next, h)
	case stored.Hash != h.hash:
		refuse(w, r, http.StatusUnprocessableEntity, "idempotency_key_reused",
			"the Idempotency-Key was sent before with another request")
	case stored.Token != "":
		refuse(w, r, http.StatusConflict, "idempotency_key_in_use",
			"the first request with this Idempotency-Key is still running; retry it later")
	default:
		k.replay(w, r, stored)
	}
}

// claim stores h's lock as its record for the lock TTL unless the record is there, and returns that record with
// found set.
func (k *keeper) claim(ctx context.Context, h hold) (stored record, found bool, err error) {
	ctx, cancel := context.WithTimeout(ctx, redisTimeout)
	defer cancel()

	value, err := k.client.SetArgs(ctx, h.name, h.lock, goredis.SetArgs{
		Mode: "NX",
		TTL:  k.cfg.LockTTL,
		Get:  true,
	}).Result()
	if errors.Is(err, goredis.Nil) {
		return record{}, false, nil
	}
	if err != nil {
		return record{}, false, errstack.Wrap(err, "claim idempotency key")
	}

	if err := json.Unmarshal([]byte(value), &stored); err != nil {
		return record{}, false, errstack.Wrap(err, "decode idempotency record")
	}
	return stored, true, nil
}

// run runs next for the request that holds h, then keeps or deletes h's record as its response allows.
func (k *keeper) run(w http.ResponseWriter, r *http.Request, next http.Handler, h hold) {
	response := newRecorder(w, maxStoredBody)
	answered := false
	defer func() {
		// Reached unanswered only while next panics; the panic goes on, to httpserver.Recover.
		if !answered {
			k.release(r, h)
		}
	}()

	next.ServeHTTP(response, r)
	answered = true

	k.settle(r, h, response)
}

// settle keeps response as h's record when it may be replayed, and deletes the record otherwise.
func (k *keeper) settle(r *http.Request, h hold, response *recorder) {
	status := response.result()
	switch {
	case !replayable(status):
		k.release(r, h)
	case response.overflow:
		k.log.LogAttrs(r.Context(), slog.LevelWarn, "idempotency response too large to store",
			slog.Int("max_bytes", maxStoredBody))
		k.release(r, h)
	default:
		k.store(r, h, record{
			Hash:        h.hash,
			Status:      status,
			ContentType: response.Header().Get("Content-Type"),
			Body:        response.body.Bytes(),
		})
	}
}

// store replaces h's record with done, kept for the TTL, while the record is h's lock.
func (k *keeper) store(r *http.Request, h hold, done record) {
	ctx, cancel := settling(r.Context())
	defer cancel()

	stored, err := storeScript.Run(ctx, k.client, []string{h.name}, h.lock, encode(done),
		k.cfg.TTL.Milliseconds()).Int()
	k.logSettled(ctx, "idempotency response not stored", "store idempotency response", stored, err)
}

// release deletes h's record while it is h's lock, so a repeat of the key runs again.
func (k *keeper) release(r *http.Request, h hold) {
	ctx, cancel := settling(r.Context())
	defer cancel()

	released, err := releaseScript.Run(ctx, k.client, []string{h.name}, h.lock).Int()
	k.logSettled(ctx, "idempotency key release failed", "release idempotency key", released, err)
}

// logSettled logs at WARN a step that settles a record: with failure when it failed with err, wrapped with
// operation, or as an expired lock when it changed nothing.
func (k *keeper) logSettled(ctx context.Context, failure, operation string, changed int, err error) {
	switch {
	case err != nil:
		k.logFailure(ctx, failure, errstack.Wrap(err, operation))
	case changed == 0:
		k.log.LogAttrs(ctx, slog.LevelWarn, "idempotency lock expired", slog.Duration("lock_ttl", k.cfg.LockTTL))
	}
}

// logFailure logs err at WARN with message, adding error and, when err carries errstack frames, error_stack.
func (k *keeper) logFailure(ctx context.Context, message string, err error) {
	attrs := []slog.Attr{slog.String("error", err.Error())}
	if frames := errstack.Frames(err); frames != nil {
		attrs = append(attrs, slog.Any("error_stack", frames))
	}
	k.log.LogAttrs(ctx, slog.LevelWarn, message, attrs...)
}

// replay answers r with the response stored, marked with Idempotency-Replayed: true.
func (k *keeper) replay(w http.ResponseWriter, r *http.Request, stored record) {
	k.replays.Add(r.Context(), 1)

	header := w.Header()
	if stored.ContentType != "" {
		header.Set("Content-Type", stored.ContentType)
	}
	header.Set(replayedHeader, "true")
	w.WriteHeader(stored.Status)
	_, _ = w.Write(stored.Body)
}

// settling returns a context for the Redis calls that settle a record after next answered: it keeps ctx's
// values, such as the request ID, but not its end, so a client that has gone still has its response kept, and
// ends after 500ms.
func settling(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), redisTimeout)
}

// hold is a request's hold on its key: the name of the key's record, the request's hash, and the record that
// locks the key while the request runs, as stored.
type hold struct {
	name string
	hash string
	lock string
}

// holdOf returns the hold on the record name of a request with hash, with a lock whose token is new.
func holdOf(name, hash string) hold {
	return hold{
		name: name,
		hash: hash,
		lock: encode(record{
			Hash:  hash,
			Token: id.New(),
		}),
	}
}

// encode returns stored as JSON, which never fails for a record.
func encode(stored record) string {
	value, _ := json.Marshal(stored)
	return string(value)
}

// replayable reports whether a response with status is kept and replayed: 2xx and 4xx.
func replayable(status int) bool {
	return status >= 200 && status < 300 || status >= 400 && status < 500
}

// validKey reports whether key is at most 64 characters of printable ASCII, space to tilde.
func validKey(key string) bool {
	if len(key) > maxKeyLength {
		return false
	}
	for i := range len(key) {
		if key[i] < ' ' || key[i] > '~' {
			return false
		}
	}
	return true
}

// recordName returns the Redis key of the record of key, sent by subject on the route pattern. The key is
// hashed, so its length and characters never shape the Redis key.
func recordName(subject, pattern, key string) string {
	sum := sha256.Sum256([]byte(key))
	return "idempotency:" + subject + ":" + pattern + ":" + hex.EncodeToString(sum[:])
}

// requestHash returns the SHA-256, in hex, of method, path and body, each preceded by its length, so that no two
// requests share an input.
func requestHash(method, path string, body []byte) string {
	hash := sha256.New()
	for _, part := range [][]byte{[]byte(method), []byte(path), body} {
		hash.Write([]byte(strconv.Itoa(len(part)) + ":"))
		hash.Write(part)
	}
	return hex.EncodeToString(hash.Sum(nil))
}

// unreadable returns the problem for a request body that failed to read with err, as httpserver.DecodeJSON
// reports it.
func unreadable(err error) httpserver.Problem {
	if errors.As(err, new(*http.MaxBytesError)) {
		return httpserver.Problem{
			Status: http.StatusRequestEntityTooLarge,
			Code:   "body_too_large",
			Detail: "request body is too large",
		}
	}
	return httpserver.Problem{
		Status: http.StatusBadRequest,
		Code:   "malformed_json",
		Detail: "request body could not be read",
	}
}

// refuse answers r with a problem of status, code and detail.
func refuse(w http.ResponseWriter, r *http.Request, status int, code, detail string) {
	httpserver.WriteProblem(w, r, httpserver.Problem{
		Status: status,
		Code:   code,
		Detail: detail,
	})
}
