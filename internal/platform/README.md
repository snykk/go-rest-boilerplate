# Platform

Technical plumbing that every module may use and none owns: configuration, logging, IDs, random codes and
tokens, time, validation, the database pool and units of work, the migrator, the HTTP server with its
middleware, authentication and password hashing, tracing and metrics, build information, the process
lifecycle, scheduled jobs under leases, outgoing HTTP calls, and email.

## What belongs here

Ask: if this package moved to another repository, would it carry a business word such as `Article`, `Order`
or `Customer`? If it would, it is not platform code. Infrastructure that only one module uses stays in that
module's `gateway/` or `transport/`.

## Rules

- A platform package imports the standard library, third-party packages and other platform packages, never
  `internal/modules/` or `internal/app`. `internal/archtest` enforces this.
- Platform packages hold no global state that callers configure; the composition root in `internal/app`
  builds and passes what is needed.
- Every exported identifier documents its contract, as for the rest of the code (see
  [AGENTS.md](../../AGENTS.md)).

## Packages

| Package | Provides |
|---|---|
| `config` | `LoadSource`, `FromEnv`, `LoadDatabase`, `Reader` and `Secret`: settings from the environment and an optional `./.env`, every problem reported at once; a module reads its own settings with a `Reader`; `Secret` is a setting that formats, logs and encodes as `[REDACTED]` |
| `logger` | `New`, `Options`: a `log/slog` logger in `text` or `json` with the given attributes on every record, `request_id`, `trace_id` and `span_id` from the context, the caller's `source`, and secrets redacted; its level may be a `slog.LevelVar`. `SecretKey` reports whether a key names a secret, for the record's attributes and the request data alike |
| `errstack` | `Wrap`, `Frames`, `MaxFrames`: `Wrap` adds a message to an error, as `fmt.Errorf("<message>: %w", err)` does, and keeps the stack where `Wrap` first wrapped it; `Frames` returns that stack as `path:line` frames of the module's own code outside the HTTP middleware (`internal/platform/httpserver`, `internal/platform/auth`), innermost first, at most `MaxFrames` (10) |
| `telemetry` | `New`, `Config`, `Providers`: the OpenTelemetry tracer provider (sampling at a ratio), meter provider (with Go runtime metrics) and W3C propagator, pushing over OTLP/HTTP when a collector endpoint is set; `Shutdown` flushes both. The resource adds the host and a `service.instance.id`; a view drops `server.address` and `server.port` from the `http.server.*` metrics; `ErrorHandler` logs OpenTelemetry's own errors |
| `buildinfo` | `Get`, `Info`: the version and commit of the binary, from `-ldflags` or what the Go toolchain recorded |
| `requestid` | `Header`, `With`, `From`, `Valid`: the request ID in a context, and the check for incoming IDs |
| `id` | `New`, `Generator`: UUIDv7 identifiers |
| `random` | `Generator`: from `crypto/rand`, a `Code` of six digits, each of the million equally likely, and a `Token` of 32 bytes in unpadded base64url |
| `clock` | `Real`: the current time in UTC, in whole microseconds |
| `validate` | `Struct`, `Errors`, `FieldError`: struct validation that names each invalid field by its path in the JSON body, such as `items[1].quantity`, and never repeats a submitted value |
| `database` | `Open`: a pgx pool, pinged before use, with `WithTelemetry` for a span and a duration per query and the pool's statistics; `Querier`: a pool or a transaction, which gateways take so the same repository runs alone or in a unit of work; `InTransaction` runs a gateway's transaction, or a savepoint on a transaction, and wraps a failed begin or commit with `errstack`; the work's error comes back unchanged |
| `migrate` | `New`: a goose provider over embedded SQL migrations, out-of-order versions allowed; apart from `database` so the server binary does not carry goose |
| `httpserver` | `Run`, `Serve`, `Config`: graceful serving; `Chain` and the middleware `Instrument` (a span and metrics per request), `RequestID`, `AccessLog` (one record per request, with the request's query and body as `RequestData` configures them: redacted by key and cut at a size), `Recover`, `SecurityHeaders`, `CORS` (`WithAllowedHeaders` and `WithExposedHeaders` add the headers an API needs to its policy), `BodyLimit`; `AddLogAttrs` and `RecordError`: attributes, and an unexpected error with its `errstack` frames, added to the request's access record from any code on its path; `ClientIP`; `Problem`, `WriteProblem`, `ValidationProblem`, `WriteJSON`, `DecodeJSON`; `Health`, `Ready`, `Check`; `LogLevel`, the operator handler for a `slog.LevelVar`; `Router` with `Group`, `Handle` and `Handler`, which names each request's span, and labels its metrics, after its route and answers unknown paths and methods with problems |
| `auth` | `Authenticate`, `Require`, `Role`: middleware that identifies the caller through an `Authenticator` (401 `unauthenticated`) and checks what it may do (403 `forbidden`); `Principal`, `WithPrincipal`, `PrincipalFrom`: the caller in a context. `StaticToken`: a bearer token for operator endpoints. A user credential scheme implements `Authenticator`, as `auth/jwt` does |
| `auth/jwt` | `Config`, `NewIssuer`, `NewVerifier`: HS256 access tokens. An `Issuer` signs a token for a subject and its roles, valid for the `Config`'s `TTL`, with the claims `sub`, `roles`, `iss`, `aud`, `iat` and `exp`; a `Verifier`, an `Authenticator`, takes `Authorization: Bearer <token>` and accepts only a token signed with HS256 and the configured secret that has an unexpired `exp` (within the `Leeway`), a `sub` and the configured `iss` and `aud`. Every refusal wraps `ErrUnauthenticated` and never repeats the token. `NewIssuer` and `NewVerifier` refuse a secret shorter than `MinSecretLength` (32) bytes, an empty issuer or audience and, for the `Verifier`, a negative `Leeway`, and `NewIssuer` also a `TTL` that is not positive and a nil clock, so a wrong setting stops the process at start-up. The secret is a `config.Secret` and never prints |
| `password` | `NewBcrypt`, `Bcrypt`: passwords hashed and compared with bcrypt at one cost; `CompareDummy` compares against a hash made once at the same cost, so a sign-in for an account that does not exist takes as long as one with a wrong password |
| `events` | `NewBus`, `Subscribe`, `Publish`: an in-process event bus. Handlers of an event's exact type run in the publisher's goroutine, each in a span of its own. A handler's error is logged as `event handler failed` with `error` and, when the error carries `errstack` frames, `error_stack`; a panic as `event handler panicked` with `panic` and `stack`. Neither stops the next handlers. Delivery is at most once |
| `lifecycle` | `Component`, `ComponentFunc`, `Run`: components that run together and stop together within a timeout; `Closers`: resources closed in reverse order |
| `lease` | `New`, `NewHolder`, `Leases`, `LoadConfig`: leader leases in the Postgres table `leases`, for work that must run on one replica at a time. `Acquire` takes, renews or takes over a lease in one statement on the database's clock; `Release` gives it up at once. A lease is advisory, so the work under it is idempotent. A project that uses leases creates the table with the layout in the package's comment |
| `cron` | `Job`, `NewRunner`, `Runner`: jobs that each run every interval on the one replica holding the job's `lease`. A run has a span of its own, a request ID, a timeout and panic recovery, and is counted in `cron_runs_total`; a failure is logged as `cron job failed` with `error` and `error_stack`, a panic as `cron job panicked`. `Run`, a `lifecycle` component, waits for the runs in progress when it stops and gives the leases up. The interval counts from the start of the replica |
| `httpclient` | `New`, `Client`, `Config`, `LoadConfig`: outgoing HTTP calls with a timeout per attempt, retries with backoff for the calls the caller marks idempotent, a client span per request that carries the trace on, and one log record per call, `outgoing http request`. The request's query, headers and bodies stay out of the spans, the log and the errors |
| `mailer` | `Message`, `Sender`, `Enqueuer`, `SMTP`, `Queue`, `Recorder`, `LoadConfig`, `MaxQueueSize`: plain-text email, with an optional HTML version sent as `multipart/alternative`, over SMTP (STARTTLS and PLAIN optional, one timeout for a whole delivery, the password a `config.Secret`); `SMTP` refuses a sender or a recipient whose address holds whitespace, a control character, `<` or `>`, or whose local part needs quotes, so no address can add a parameter to the SMTP envelope, and accepts addresses outside ASCII; a `Queue` holds up to `MaxQueueSize` (10,000) messages and sends them in the background through a `Sender` while its `Run`, a `lifecycle` component, runs; after `Run`'s context ends, the queue drains, sending what it holds for up to its drain timeout, then drops the rest and logs their number; once the drain ends, `Enqueue` drops every new message and logs it, as it does when the queue is full, so none is lost without a trace; a `Recorder` keeps messages in memory for tests. Only a message's `Kind` is logged, never its recipient, subject or body |
