# go-rest-boilerplate

A minimal, REST-first starting point for HTTP APIs in Go. Feature modules live under `internal/modules`,
each with Clean Architecture layers inside: a domain, use cases that own their ports, a REST transport and a
Postgres gateway. They are served by `net/http` over shared platform packages. The core ships with one
reference module, `article`, and the seams most services need: units of work, settings per module,
authentication and in-process events. [docs/extending.md](docs/extending.md) shows where everything else plugs
in, such as background jobs, an outbox, caching and rate limits.

## Features

- `net/http` routing with `ServeMux` patterns, graceful shutdown, and health and readiness probes.
- RFC 9457 problem responses with stable error codes and request IDs.
- Middleware: request IDs, structured access logs, panic recovery, security headers, CORS, and body limits.
  Client IPs come from `X-Forwarded-For` only behind trusted proxies.
- PostgreSQL through pgx, with embedded goose migrations that tolerate versions merged out of order.
- Clean Architecture kept honest: entities guard their own state, use cases return plain output models,
  ports belong to the use cases, and a test enforces the import rules.
- Units of work: repositories that run on a pool or on a transaction, so writes through several of them
  commit or roll back together; updates hold the entity's row lock.
- An authentication seam: middleware for any credential scheme, with roles. JWT access tokens plug into it,
  with bcrypt password hashing and random codes and tokens for a sign-in module.
- Email over SMTP through a bounded background queue, so a request never waits for the mail server. The core
  does not wire it; a feature that sends mail does, as [docs/extending.md](docs/extending.md#email) shows.
- Secret settings that never print: a password, a token or a connection string stays out of logs and
  formatted output.
- A process lifecycle: components that run and stop together, and resources closed in reverse order.
- Production logging with `log/slog`, in text or JSON:
  - the service, version and environment on every record;
  - the request, trace and span IDs of the request, and the file and line of the logging call;
  - one record per request with its query and body, redacted by key, the caller and, for an unexpected
    error, the code path from the gateway that met it up through the use case;
  - secrets redacted;
  - a level that operators change while the service runs.
- OpenTelemetry traces and metrics:
  - W3C trace context from callers;
  - a span per request named after its route, and one per SQL query;
  - request durations per route, query durations, connection pool statistics and Go runtime metrics;
  - both pushed over OTLP/HTTP to a collector;
  - request IDs equal to the trace ID;
  - a compose profile with an OpenTelemetry Collector and Jaeger.
- Configuration from environment variables, with an optional `.env` file; each module reads its own settings.
- Validation messages that never repeat the submitted value.
- OpenAPI generated from handler annotations, served with Swagger UI.
- Tests: table-driven unit tests with gomock, integration tests on real Postgres in Docker, and the
  architecture's import rules as a test.
- Tooling: a distroless container image, a compose stack, golangci-lint, and CI with drift checks for the
  generated code.
- Example lines that grow the core into fuller services, each a branch of its own: see [Examples](#examples).

## Quick start

Requires Docker.

```sh
docker compose -f deployment/compose.yml up --build -d
curl localhost:8080/ready
curl -X POST localhost:8080/v1/articles -H 'Content-Type: application/json' \
  -d '{"slug":"hello-world","title":"Hello, world","body":"The first article."}'
docker compose -f deployment/compose.yml down -v
```

The stack starts Postgres, applies the migrations once, then serves the API on `:8080`. The Swagger UI is at
<http://localhost:8080/swagger/index.html>.

## Local development

Requires Go 1.26 or newer and a PostgreSQL server.

```sh
cp .env.example .env
```

Point `DATABASE_URL` in `.env` at your database, then:

```sh
make migrate-up
make run
```

`make help` lists every target. [AGENTS.md](AGENTS.md) holds the rules for changing the code: architecture,
conventions, and the definition of done.

## Configuration

Variables come from the environment and, when present, from `./.env`; the environment wins. An empty value
counts as unset.

| Variable | Default | Notes |
|---|---|---|
| `APP_ENV` | `development` | `development` or `production` |
| `SERVICE_NAME` | `go-rest-boilerplate` | The service in log records and traces |
| `HTTP_ADDR` | `:8080` | |
| `HTTP_READ_HEADER_TIMEOUT` | `5s` | Go duration syntax |
| `HTTP_READ_TIMEOUT` | `15s` | |
| `HTTP_WRITE_TIMEOUT` | `15s` | |
| `HTTP_IDLE_TIMEOUT` | `60s` | |
| `HTTP_SHUTDOWN_TIMEOUT` | `10s` | How long requests in flight may run after SIGTERM; the components get a second more to stop, then the resources as long again to close, so a container's stop grace period must exceed twice this (`deployment/compose.yml` sets 25s) |
| `HTTP_BODY_LIMIT_BYTES` | `1048576` | |
| `HTTP_TRUSTED_PROXIES` | none | Comma-separated CIDRs of reverse proxies whose `X-Forwarded-For` is trusted |
| `HTTP_CORS_ALLOWED_ORIGINS` | `*` in development | Comma-separated; required in production |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error` |
| `LOG_FORMAT` | `text` in development, `json` in production | `text` or `json` |
| `LOG_SOURCE` | `true` | Adds `source`, the file and line of each logging call |
| `LOG_REDACT_KEYS` | none | Key names, comma-separated, matched whole and in any case: their values in a request's body or query are written as `[REDACTED]` |
| `LOG_BODY_MAX_BYTES` | `4096` | The longest request body or query a record keeps, after redaction; `0` keeps none |
| `SWAGGER_ENABLED` | `true` in development, `false` in production | |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | none | OTLP/HTTP base URL of the collector traces and metrics are pushed to, such as `http://collector:4318`; the other `OTEL_EXPORTER_OTLP_*` variables of the process environment also apply, and `OTEL_RESOURCE_ATTRIBUTES` adds resource attributes |
| `TRACING_SAMPLE_RATIO` | `1` | Share of new traces recorded, 0 to 1; a trace the caller sampled is always recorded; metrics are never sampled |
| `METRICS_EXPORT_INTERVAL` | `60s` | How often metrics are pushed |
| `ADMIN_TOKEN` | none | Bearer token of the operator endpoints under `/admin`, at least 32 characters; unset, they do not exist |
| `DATABASE_URL` | required | pgx connection string; pool settings through URL parameters such as `pool_max_conns` |
| `ARTICLE_DEFAULT_PAGE_SIZE` | `20` | Articles in a list that asks for no `limit` |
| `ARTICLE_MAX_PAGE_SIZE` | `100` | The most articles a list returns; not below `ARTICLE_DEFAULT_PAGE_SIZE` |

A setting whose name starts with a module's name, such as `ARTICLE_`, belongs to that module and is read by
its `config.go`. Every invalid or missing setting is reported at start-up in one error.

## API

| Method | Path | Success |
|---|---|---|
| GET | `/health` | 200 while the process serves |
| GET | `/ready` | 200 when the database answers, 503 otherwise |
| POST | `/v1/articles` | 201 with `Location` |
| GET | `/v1/articles?limit=&offset=` | 200, published articles, newest first |
| GET | `/v1/articles/{id}` | 200 for a published article, 404 for a draft |
| GET | `/v1/articles/drafts?limit=&offset=` | 200, drafts, newest first |
| GET | `/v1/articles/drafts/{id}` | 200 for a draft |
| PATCH | `/v1/articles/{id}` | 200 |
| POST | `/v1/articles/{id}/publish` | 200 |
| DELETE | `/v1/articles/{id}` | 204 |

Errors are `application/problem+json`:

```json
{
  "type": "about:blank",
  "title": "Conflict",
  "status": 409,
  "detail": "slug is already used by another article",
  "code": "slug_taken",
  "request_id": "0193f0a2-6c1e-7b3d-9a52-3f0f6a1d2c44"
}
```

A `422 validation_failed` problem adds `"errors": [{"field": "title", "rule": "required", "message": "is
required"}]`. Every response carries `X-Request-ID`. The error codes of each endpoint are listed in the
module card, [internal/modules/article/README.md](internal/modules/article/README.md), and in the OpenAPI
document at `/swagger/doc.json`.

`field` is the path of the invalid field in the body, such as `title` or `items[1].quantity`.

## Observability

- **Logs.**
  - Every record carries `service`, `version` and `env`. Inside a request it also carries `request_id`,
    `trace_id` and `span_id`, and with `LOG_SOURCE` it carries `source`, the file and line of the logging
    call.
  - Each request writes one access record, `http request`, with `method`, `route` (the route pattern, or
    `unmatched`), `path` (as sent, escaped, cut at 2048 bytes), `status`, `bytes`, `duration_ms` and
    `client_ip`, and, when they apply:
    - `request.query`, the query's parameters as a JSON object, or a marker when the query does not parse;
    - `request.body`, the body the handler read: when it is one JSON value, whatever its `Content-Type`, as
      sent without the whitespace between its tokens; any other body, one the handler did not read to its
      end, or one over 1 MiB, as a marker such as `[multipart/form-data, 5120 bytes]`;
    - `code`, the problem's code, when the response is a problem;
    - `errors`, when the problem lists invalid fields, as `validation_failed` does: the `field`, cut at 128
      bytes, and `rule` of each, at most 20, with `errors_total`, their number, when there are more;
    - `user_id`, when `auth.Authenticate` identified the caller;
    - `error` and `error_stack`, for an unexpected error: its text and, when a gateway wrapped it with
      `errstack`, the frames from that gateway up through the use case and the handler, without those of the
      HTTP middleware (`httpserver`, `auth`), innermost first, at most 10;
    - `panic` and `stack`, for a panic;
    - the attributes that code on the request's path adds with `httpserver.AddLogAttrs`.

    ```json
    {"time":"…","level":"ERROR","msg":"http request","service":"go-rest-boilerplate","version":"dev",
     "env":"development","method":"POST","route":"POST /v1/articles","path":"/v1/articles","status":500,
     "bytes":167,"duration_ms":81,"client_ip":"192.168.65.1",
     "request":{"body":"{\"slug\":\"hello\",\"title\":\"Hello\",\"body\":\"B\"}"},
     "error":"insert article: failed to connect to `user=app database=app`: …",
     "error_stack":["internal/modules/article/gateway/postgres/article_repo.go:43",
                    "internal/modules/article/gateway/postgres/create.go:16",
                    "internal/modules/article/usecase/create.go:24",
                    "internal/modules/article/transport/rest/create.go:43"],
     "code":"internal","request_id":"…","trace_id":"…","span_id":"…","source":"…"}
    ```

  - Levels: probes (`/health`, `/ready`) at `DEBUG`; a response with status 500 or more at `ERROR`, with 400
    or more at `WARN`, and any other at `INFO`; a request that panicked at `ERROR`, whatever its status or
    path. `LOG_LEVEL=warn` keeps refused requests and server errors only. A record the level filters out is
    never built, so it costs no parsing or redaction.
  - Redaction: in every record, the value of a key that contains `password`, `passwd`, `secret`, `token`,
    `authorization`, `cookie`, `api_key`, `apikey` or `private_key`, in any case, is written as `[REDACTED]`.
    In `request.query` and `request.body` that holds at any depth, inside arrays too, and also for the key
    names `LOG_REDACT_KEYS` lists, matched whole and in any case. The query and a JSON body are then cut at
    `LOG_BODY_MAX_BYTES` bytes, with `…[truncated, <n> bytes]` appended; `0` keeps neither. The access record
    holds no header. Nothing else is redacted: `path` is written as sent, cut at 2048 bytes, whatever
    `LOG_BODY_MAX_BYTES`, so a secret never goes in a path segment; `error`, `panic` and the attributes a
    module adds are written as they are, so an error message never quotes a submitted value, and an
    `errstack.Wrap` message names an operation, never a value.
  - Logs hold personal data: `request.body` keeps what the client sent, such as a name or an email address,
    unless its key is redacted. Limit who may read the logs and how long they are kept, list a project's
    sensitive keys in `LOG_REDACT_KEYS`, or set `LOG_BODY_MAX_BYTES=0` where no body or query may be kept;
    the path stays.
- **Traces.**
  - A request continues the caller's `traceparent`. Its span is named after its route, such as
    `GET /v1/articles/{id}`.
  - Each SQL query is a child span named after its operation, without its arguments.
  - Without `OTEL_EXPORTER_OTLP_ENDPOINT`, the IDs still exist but no span is pushed.
  - A request without `X-Request-ID` gets its trace ID as its request ID, so one ID finds it in the logs
    and in the traces. Requests that continue one caller's trace therefore share a request ID; their span
    IDs tell them apart.
- **Metrics**, pushed to the same collector every `METRICS_EXPORT_INTERVAL`:
  - `http.server.request.duration`, by method, status and `http.route`, never by raw path or `Host` header;
  - `db.client.operation.duration`, by SQL operation;
  - `pgxpool.*`, such as acquired, idle and maximum connections and the time spent waiting for one;
  - `go.*`: goroutines, memory and garbage collection.
- **Resource.** Spans and metrics name the process with `service.name`, `service.version`,
  `deployment.environment.name`, `host.name` and a `service.instance.id` of its own, so the series of two
  replicas never merge. `OTEL_RESOURCE_ATTRIBUTES` adds attributes, such as the pod's, and may set the
  instance ID; a malformed value stops the start-up. Errors of the telemetry itself, such as a failed export,
  are logged at `WARN`.
- **Collector and Jaeger locally:**

  ```sh
  OTEL_EXPORTER_OTLP_ENDPOINT=http://otel-collector:4318 docker compose -f deployment/compose.yml --profile telemetry up --build
  ```

  Traces are at <http://localhost:16686>. The collector prints the metrics to its log, and
  [deployment/otel-collector.yaml](deployment/otel-collector.yaml) is where a real metrics backend, such as
  Prometheus or Grafana Mimir, would be configured.
- **Log level at runtime**, when `ADMIN_TOKEN` is set:

  ```sh
  curl -X PUT localhost:8080/admin/log-level -H "Authorization: Bearer $ADMIN_TOKEN" -d '{"level":"debug"}'
  ```

- **Build info.** The image's `VERSION` and `COMMIT` build arguments set the version on logs and traces,
  for example `docker build --build-arg VERSION=v1.0.0 --build-arg COMMIT=$(git rev-parse HEAD) …`.

## Project structure

```
cmd/server, cmd/migrate     the two binaries
internal/app                composition root: process lifecycle, modules, route map, middleware
internal/modules/article    the reference module: domain, usecase, transport/rest, gateway/postgres,
                            gateway/eventbus, contract, api.go
internal/platform/*         config, logger, errstack, telemetry, buildinfo, requestid, id, random, clock,
                            validate, database, migrate, httpserver, auth (and auth/jwt), password, mailer,
                            events, lifecycle, lease, cron, httpclient
internal/archtest           the import rules as a test
internal/testenv            Postgres for integration tests
migrations/                 SQL migrations, embedded into the migrate binary
api/openapi                 generated OpenAPI document
deployment/                 Dockerfile, compose.yml and the OpenTelemetry Collector configuration
docs/extending.md           where each common capability plugs in
```

## Adding a module

Follow [internal/modules/README.md](internal/modules/README.md): the module anatomy, the steps, and the
rules for ports and for calls between modules.

## Extending

[docs/extending.md](docs/extending.md) names the place for each capability a growing service adds: units of
work, module settings, authentication, background jobs, events and the outbox, caching, external APIs,
OpenTelemetry, rate limits, idempotency keys, multi-tenancy, feature flags and gRPC.

## Examples

An example line is a branch beside `master` that grows the core into a fuller service and receives only
release merges; [RELEASING.md](RELEASING.md#example-lines) describes how a line is released and kept in
step with `master`.

| Line | Built on | Modules | What it shows | Start |
|---|---|---|---|---|
| [`examples/standard-blog`](https://github.com/snykk/go-rest-boilerplate/tree/examples/standard-blog) | [`v0.6.1`](https://github.com/snykk/go-rest-boilerplate/tree/v0.6.1) | `article`, `identity`, `comment` | Sign-in with JWT and roles, modules calling each other through their APIs, an in-process event, email through Mailpit, seed data, and request logs where each module records its unexpected errors with their stack and `identity` declares its own secret keys | `git clone --branch examples/standard-blog https://github.com/snykk/go-rest-boilerplate.git` |
| [`examples/advanced-ecommerce`](https://github.com/snykk/go-rest-boilerplate/tree/examples/advanced-ecommerce) | [`v0.6.1`](https://github.com/snykk/go-rest-boilerplate/tree/v0.6.1) | `article`, `account`, `catalog`, `inventory`, `voucher`, `cart`, `order`, `payment`, `report`, `review`, `notification` | An online store's backend, from the cart to an order paid by webhook and delivered, or cancelled and refunded: steps across modules without a shared transaction, an outbox and Redis Streams, scheduled jobs under a lease, a cache, rate limits, idempotency keys, a fake payment provider, and a sales report built from events alone | `git clone --branch examples/advanced-ecommerce https://github.com/snykk/go-rest-boilerplate.git` |

**Learning path.** Start on `master`, then go on to `examples/standard-blog`, then to `examples/advanced-ecommerce`:

1. On `master`, read [AGENTS.md](AGENTS.md) for the rules of the code, the
   [card of the `article` module](internal/modules/article/README.md) for one module from its domain to its
   endpoints, and [docs/extending.md](docs/extending.md) for where each capability plugs in.
2. On each line, read the section of its README named after it,
   [Examples: standard-blog](https://github.com/snykk/go-rest-boilerplate/blob/standard-blog/v0.6.1/README.md#examples-standard-blog) and
   [Examples: advanced-ecommerce](https://github.com/snykk/go-rest-boilerplate/blob/advanced-ecommerce/v0.6.3/README.md#examples-advanced-ecommerce),
   for what the line adds and how to run it. The section's learning path, of
   [the standard line](https://github.com/snykk/go-rest-boilerplate/blob/standard-blog/v0.6.1/README.md#learning-path) and of
   [the advanced one](https://github.com/snykk/go-rest-boilerplate/blob/advanced-ecommerce/v0.6.3/README.md#learning-path),
   then walks the line's commits in order, one step per commit.

## Testing

```sh
make test
make test-integration
make lint
```

`make test` runs the unit tests and the architecture test; `make test-integration` also runs the tests against
Postgres in Docker.

- **Unit tests** are table-driven, one test function per unit, with gomock mocks generated by `make generate`.
- **Integration tests** carry the build tag `integration`. Each test binary starts one Postgres container,
  and each test gets a database of its own in it.
- **The architecture test** (`internal/archtest`) fails when a package imports across a forbidden boundary.

On Windows with Docker Desktop, run the integration tests with `TESTCONTAINERS_RYUK_DISABLED=true`, and keep
running the packages one at a time (`make test-integration` does).

## Versions

| Version | Release | Structure |
|---|---|---|
| [`v0.1.0`](https://github.com/snykk/go-rest-boilerplate/tree/v0.1.0) | go-rest-boilerplate initial release | Gin, layers versioned under `v1`, sqlx, JWT and OTP activation |
| [`v0.2.0`](https://github.com/snykk/go-rest-boilerplate/tree/v0.2.0) | go-rest-boilerplate bounded contexts release | `users` and `auth` bounded contexts, refresh tokens, observability |
| [`v0.3.0`](https://github.com/snykk/go-rest-boilerplate/tree/v0.3.0) | go-rest-boilerplate modular core release | A minimal modular monolith on `net/http`: one reference module, platform packages, architecture test |
| [`v0.4.0`](https://github.com/snykk/go-rest-boilerplate/tree/v0.4.0) | go-rest-boilerplate platform packages release | JWT access tokens, password hashing, random codes and tokens, an SMTP mailer, and secret settings that never print |
| [`v0.4.1`](https://github.com/snykk/go-rest-boilerplate/tree/v0.4.1) | go-rest-boilerplate example lines release | Release tooling for example lines; the problem code of a refused value |
| [`v0.4.2`](https://github.com/snykk/go-rest-boilerplate/tree/v0.4.2) | go-rest-boilerplate examples hub release | The Examples section, guide links to the standard example, and a weekly merge check of the example lines |
| [`v0.5.0`](https://github.com/snykk/go-rest-boilerplate/tree/v0.5.0) | go-rest-boilerplate request logging release | Request data, caller and the origin of errors in each request's record, with levels that decide what is written |
| [`v0.6.0`](https://github.com/snykk/go-rest-boilerplate/tree/v0.6.0) | go-rest-boilerplate error origins release | Where a failed transaction or event handler broke, in its log record (`database.InTransaction`); the examples hub on `standard-blog/v0.5.0` |
| [`v0.6.1`](https://github.com/snykk/go-rest-boilerplate/tree/v0.6.1) | go-rest-boilerplate security scans release | A vulnerable dependency upgraded, security scans of release branches and example lines, invalid fields named by their path; the examples hub on both lines at `v0.6.0` |
| [`v0.7.0`](https://github.com/snykk/go-rest-boilerplate/tree/v0.7.0) | go-rest-boilerplate CORS headers release | Headers an API adds to the CORS policy, so a page on another origin can use its idempotency keys; the examples hub on `standard-blog/v0.6.1` and `advanced-ecommerce/v0.6.3` |
| [`v0.8.0`](https://github.com/snykk/go-rest-boilerplate/tree/v0.8.0) | go-rest-boilerplate background jobs and HTTP client release | Scheduled jobs that run on one replica, under leases in Postgres, and an HTTP client for external APIs, both from the advanced example |

`git checkout v0.2.0` shows an earlier structure in full. [CHANGELOG.md](CHANGELOG.md) records what each
release changed, and [RELEASING.md](RELEASING.md) describes how a change becomes a release.

## Contributing

[CONTRIBUTING.md](CONTRIBUTING.md) describes how to propose a change, and [SECURITY.md](SECURITY.md) how to
report a vulnerability privately. Everyone taking part follows the [Code of Conduct](CODE_OF_CONDUCT.md).

## License

[MIT](LICENSE)
