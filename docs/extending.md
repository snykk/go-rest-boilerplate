# Extending the core

The core holds what nearly every service needs and nothing more. This guide names the place where each common
capability plugs in, so it lands in the same spot in every project and the layer rules still hold. Sections
marked *in core* are built and tested; the others are patterns to follow when a feature needs them. Where an
[example line](../README.md#examples) implements a pattern, its section links to the code.

| Need | Where it plugs in | Status |
|---|---|---|
| [Writes that succeed or fail together](#units-of-work) | a `UnitOfWork` port, repositories on `database.Querier` | in core |
| [A module's own settings](#module-settings) | `<module>/config.go`, `internal/app/config.go` | in core |
| [Authentication and roles](#authentication) | an `auth.Authenticator`, route groups in `internal/app/routes.go` | seam in core |
| [Background work](#background-work): consumers, the outbox relay, scheduled jobs, tickers | components of `cmd/server`, `<module>/transport/event/`, `<module>/transport/cron/`; `internal/platform/cron` for scheduled jobs | pattern; scheduled jobs a package in core, not wired |
| [Email](#email) | `internal/platform/mailer`, a component of `cmd/server`, `<module>/gateway/mail/` | package in core, not wired |
| [Events between modules](#events-and-the-outbox) | `<module>/contract/`, `internal/platform/events`; an outbox table and a relay for what must not be lost | in-process bus in core; outbox a pattern |
| [Cross-cutting concerns for every transport](#cross-cutting-concerns-at-the-use-case-boundary) | a decorator in the module root | pattern |
| [Queries with a shape of their own](#queries-and-read-models) | a query port and a read model | pattern |
| [Caching](#caching) | a decorator over a port | pattern |
| [Calling an external API](#external-apis) | `<module>/gateway/<provider>/` over `internal/platform/httpclient` | package in core, not wired |
| [Logs of a request](#logs-of-a-request) | `httpserver.AccessLog`; `httpserver.AddLogAttrs` on the request's path; `errstack` in gateways | in core |
| [Tracing](#tracing-with-opentelemetry) | `internal/platform/telemetry`; spans around use cases and outgoing calls | in core |
| [Metrics](#metrics) | `internal/platform/telemetry`; business metrics in a decorator | in core |
| [Rate limits and idempotency keys](#rate-limits-and-idempotency-keys) | middleware on a route group | pattern |
| [Multi-tenancy](#multi-tenancy) | `auth.Principal`, use case inputs, gateways | pattern |
| [Feature flags](#feature-flags) | a port in `usecase/ports.go` | pattern |
| [Another transport, such as gRPC](#another-transport) | `<module>/transport/grpc/`, a server component | pattern |
| [Moving a module into its own service](#moving-a-module-into-its-own-service) | the consumer's `gateway/<provider>/` | pattern |

## Units of work

*In core.* A use case whose writes go through more than one repository, and must all happen or none, runs them
in one unit of work. The unit of work hands the use case repositories built on one transaction, so the code
shows which calls belong to it. The use case declares the port in its `ports.go`:

```go
// UnitOfWork runs writes that succeed or fail together.
type UnitOfWork interface {
	// Do calls work with repositories that share one transaction. It commits when work returns nil, and rolls
	// back and returns work's error when it does not.
	Do(ctx context.Context, work func(repositories Repositories) error) error
}

// Repositories are the repositories of one unit of work.
type Repositories struct {
	Orders OrderRepository
	Stock  StockRepository
}
```

Inside `work` the use case calls only the repositories it is handed:

```go
err := s.uow.Do(ctx, func(repositories Repositories) error {
	if err := repositories.Orders.Create(ctx, order); err != nil {
		return err
	}
	return repositories.Stock.Reserve(ctx, order.Lines)
})
```

The module's gateway implements the port. Repositories take a `database.Querier`, which a pool and a
transaction both are, so the gateway builds each one on the transaction:

```go
// UnitOfWork runs units of work on the module's tables.
type UnitOfWork struct{ pool *pgxpool.Pool }

func (u *UnitOfWork) Do(ctx context.Context, work func(repositories usecase.Repositories) error) error {
	return database.InTransaction(ctx, u.pool, "order unit of work", func(transaction pgx.Tx) error {
		return work(usecase.Repositories{Orders: NewOrderRepo(transaction), Stock: NewStockRepo(transaction)})
	})
}
```

A failed begin or commit comes back from `database.InTransaction` wrapped with `errstack`, so the request's
record shows where the transaction failed, and the error `work` returns comes back unchanged.

- `Repositories` holds only the module's own repositories, so a unit of work never spans two modules. Another
  module learns of the change through an event (see [Events and the outbox](#events-and-the-outbox)).
- The transaction is never hidden in the context: a call that should join it has to be made through `repositories`.
- Keep units of work short, and never call an external API inside one: the transaction holds its locks until
  the call returns.
- A change to one entity needs no unit of work: `Update(ctx, id, change)` already holds the entity's lock in a
  transaction of its own, or in a savepoint when its repository runs on a transaction.

The [standard example](../README.md#examples) does this in its `identity` module: the
[unit of work](https://github.com/snykk/go-rest-boilerplate/blob/standard-blog/v0.6.1/internal/modules/identity/gateway/postgres/unit_of_work.go)
builds the module's four repositories on one transaction, and
[signing in](https://github.com/snykk/go-rest-boilerplate/blob/standard-blog/v0.6.1/internal/modules/identity/usecase/login.go)
clears the user's failed sign-ins and stores the new session in one unit of work.

## Module settings

*In core.* A module reads its own settings in `<module>/config.go`; `article/config.go` is the example.

1. Add a field to the module's `Config` and read it in `LoadConfig` with a `config.Reader`. Name the variable
   after the module (`ARTICLE_MAX_PAGE_SIZE`), and record a rule between settings with `Reader.Fail`.
2. A new module adds its `Config` to `app.Config` and its `LoadConfig` to `app.LoadConfig`, so the
   problems of every module are reported at start-up together.
3. `module.go` hands the values to the parts that need them; use cases receive plain values, such as
   `usecase.PageSize`, never a type from `internal/platform`.
4. Add the variable to `.env.example`, the configuration table in `README.md` and the module card.

A secret, such as an API key, comes from the environment or a secret store, never from a committed file, and the
module's `Config` holds it as a `config.Secret`.

## Authentication

*Seam in core.* `internal/platform/auth` holds what every scheme shares: the caller (`Principal`), the
middleware that identifies it (`Authenticate`) and the one that checks its roles (`Require`). The scheme
itself is an `Authenticator`; `internal/platform/auth/jwt` provides one for HS256 access tokens. Build the
verifier in `app.open` from the module's settings: `jwt.NewVerifier` refuses a secret shorter than
`jwt.MinSecretLength` bytes, an empty issuer or audience and a negative leeway, and its error stops start-up.
Register a closer for anything a custom scheme runs in the background, and mount the verifier on route groups
in `internal/app/routes.go`:

```go
v1 := router.Group("/v1")
signedIn := v1.Group("", auth.Authenticate(verifier, "Bearer", log))
featureModules.article.RegisterRoutes(v1, signedIn.Group("", auth.Require(auth.Role("editor"))))
featureModules.order.RegisterRoutes(signedIn)
featureModules.report.RegisterRoutes(signedIn.Group("/admin", auth.Require(auth.Role("admin"))))
```

A module with both public and protected endpoints takes one group of each in its `RegisterRoutes`, as
`article` does: anyone reads articles, and only editors change them. The core passes `/v1` for both.

- A handler reads the caller with `auth.PrincipalFrom(r.Context())` and passes what the use case needs in its
  input (`CreateInput{AuthorID: principal.ID, …}`). Use cases never look for the caller in the context, so their
  inputs and tests show who acts.
- Rules about ownership ("only the author edits a draft") belong in the domain or the use case; middleware
  checks only who the caller is and its roles.
- Sign-in, token issuing and refresh are features: they go in a module of their own, such as `identity`.
  Version `v0.2.0` shows one.
- A sign-in module signs tokens with `jwt.NewIssuer`, which also takes a positive `TTL` and a clock, and
  returns the token with the time it expires. Its `LoadConfig` reads the secret with `config.NewSecret`, so the
  value never prints, and reports one shorter than `jwt.MinSecretLength` together with its other settings.
- A sign-in module hashes passwords with `password.NewBcrypt` and, for an unknown account, compares with
  `CompareDummy`, so the answer takes as long as for a wrong password.
- A sign-in module draws its verification codes, and its reset and refresh tokens, with `random.Generator`
  from `internal/platform/random`.
- An error from an authenticator that does not wrap `ErrUnauthenticated`, such as an unreachable key server,
  answers 500 and is logged.

In the [standard example](../README.md#examples), the
[module.go](https://github.com/snykk/go-rest-boilerplate/blob/standard-blog/v0.6.1/internal/modules/identity/module.go)
of the `identity` module creates the issuer and the verifier from the module's settings when `app.open`
builds the modules, and hands the verifier out as its `Authenticator`.
[internal/app/routes.go](https://github.com/snykk/go-rest-boilerplate/blob/standard-blog/v0.6.1/internal/app/routes.go)
then mounts it with `auth.Authenticate` on a signed-in group, inside which `auth.Require` makes a group for
editors.

## Background work

*Pattern.* Work that does not start with a request runs inside `cmd/server`, as `lifecycle` components beside
the HTTP server. `lifecycle.Run` gives each one a goroutine of its own, cancels them all when the process
stops, and waits for them within `HTTP_SHUTDOWN_TIMEOUT` and one second more, so no goroutine outlives the
process's shutdown.

| Kind | Where | Across replicas |
|---|---|---|
| Queue consumer | `<module>/transport/event/` | the broker's consumer group shares the partitions; a record is acknowledged only after its use case returns |
| Outbox relay | `<module>/transport/event/` | each replica claims a batch (`SELECT … FOR UPDATE SKIP LOCKED`, or a claim lease); a row is published by one replica at a time |
| Scheduled job | `<module>/transport/cron/` | an exclusive job runs only on the replica holding a leader lease, or claims its slot first with a unique row per job and slot |
| Process-local ticker: cache refresh, key reload, buffer flush | `internal/app`, or the platform package it serves | every replica runs its own, since each holds its own state |

A component is a function that runs until its context ends:

```go
// OutboxRelay publishes the outbox every second until ctx ends.
func (a *App) OutboxRelay() lifecycle.ComponentFunc {
	return func(ctx context.Context) error {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return nil
			case <-ticker.C:
				a.relay.PublishBatch(ctx)
			}
		}
	}
}
```

`cmd/server` runs it with the rest: `application.Run(ctx, application.HTTPServer(), application.OutboxRelay(), application.Consumers())`.

- **The rule for a ticker.** If what it changes belongs to the process (a cache, a buffer), every replica
  runs it. If it changes shared data (rows, emails, calls to other services), it is a scheduled job and must
  run once: give it a lease or a slot claim.
- **Consumers and jobs call the use cases**, as handlers do, but no middleware runs around them. Each record or
  run starts its own span, continuing the trace a record carries through `Providers.Propagator`, and puts its
  trace ID in the context with `requestid.With`. Its logs then carry `request_id`, `trace_id` and `span_id`,
  and its SQL queries are child spans; a metric of its own goes where [Metrics](#metrics) shows.
- **Jobs and handlers of records are idempotent**: delivering a record or running a job twice has the effect of
  doing it once.
- **Stopping:** a component returns when its context ends. A consumer finishes the record in hand or leaves it
  unacknowledged for redelivery, and the relay's claims expire for another replica.
- **While they share a process, protect the requests.** Background work gets its own cap on database
  connections, so a backlog cannot empty the pool requests use; consumers process a bounded number of records
  at once; a panic in one record or run is recovered and logged.
- **Splitting is a deployment choice, not new code.** When background load must scale, deploy or fail apart
  from requests (a consumer backlog, jobs that slow the API, long grace periods, other credentials), add a role
  setting such as `SERVER_ROLES=api` and `SERVER_ROLES=events,cron`: the same image then runs as two
  deployments, each starting only its components. Until then, one deployment is simpler.

### Scheduled jobs

*Package in core, not wired.* `internal/platform/cron` runs each job every interval on the one replica that
holds the job's lease, a row that `internal/platform/lease` keeps in Postgres. A run has a span, a request ID,
a timeout and panic recovery, and is counted in the metric `cron_runs_total`. No module has a job yet, so the
application has no table `leases` and does not read `LEASE_TTL`. The first job wires them:

1. Create the table with `make migrate-create name=platform_create_leases`, with the layout in the comment of
   package `lease`.
2. Add `Lease lease.Config` to `app.Config` and compose `lease.LoadConfig` into `app.LoadConfig`. Add
   `LEASE_TTL` to `.env.example` and the configuration table in `README.md`.
3. Write the job in the module's `transport/cron/`, over an interface of the use case it calls, and return it
   from a method `Jobs` of the module:

   ```go
   // RemoveExpired returns the job identity.cleanup: every hour it removes what has expired.
   func RemoveExpired(useCases UseCases) cron.Job {
   	return cron.Job{
   		Name:    "identity.cleanup",
   		Every:   time.Hour,
   		Timeout: 30 * time.Second,
   		Run:     useCases.RemoveExpired,
   	}
   }
   ```

4. Run the jobs in `internal/app`. `NewHandler` builds the modules; build them in `app.open` instead and hand
   them to it, so the runner gets their jobs:

   ```go
   holder, err := lease.NewHolder()
   if err != nil {
   	return err
   }
   a.cron = cron.NewRunner(lease.New(pool, holder, a.cfg.Lease.TTL), a.log,
   	providers.TracerProvider, providers.MeterProvider, featureModules.identity.Jobs()...)

   // Cron returns the component that runs the scheduled jobs, and gives up their leases when it stops.
   func (a *App) Cron() lifecycle.ComponentFunc { return a.cron.Run }
   ```

   `cmd/server` runs it with the rest: `application.Run(ctx, application.HTTPServer(), application.Cron())`.
   `Run` closes the database only after the components have stopped, so the leases are given up in time.

Two limits to design a job around:

- **A lease is advisory.** A replica that stalls for longer than `LEASE_TTL` may still finish a run while
  another one starts its own, so a job is idempotent and its writes are conditional, as
  `DELETE … WHERE expires_at < now()` is.
- **The interval counts from the start of each replica**, not from the job's last run. A job that runs every
  24 hours never runs in a service that is deployed every day. Keep the interval to an hour or less; for work
  due once a day, let the use case check whether the day's work is done.

The [advanced example](../README.md#examples) runs the first three kinds of the table: the
[relay](https://github.com/snykk/go-rest-boilerplate/blob/advanced-ecommerce/v0.6.3/internal/platform/outbox/relay.go)
of its outbox, a
[consumer of a Redis stream](https://github.com/snykk/go-rest-boilerplate/blob/advanced-ecommerce/v0.6.3/internal/platform/stream/consumer.go)
that gives an event up to a dead letter stream when it keeps failing, and jobs, such as the one that
[cancels the orders nobody paid](https://github.com/snykk/go-rest-boilerplate/blob/advanced-ecommerce/v0.6.3/internal/modules/order/transport/cron/expire_orders.go).

## Email

*Package in core, not wired.* `internal/platform/mailer` sends plain-text email, with an optional HTML version,
over SMTP with STARTTLS and PLAIN when configured, and holds the SMTP password as a `config.Secret`. Its `Queue`
sends in the background, so a request never waits for the mail server, and logs only a message's `Kind`. No
module sends mail yet, so the application neither reads the `MAIL_*` settings nor runs the queue. The first
feature that sends mail wires it:

1. Add `Mail mailer.Config` to `app.Config` and compose `mailer.LoadConfig` into `app.LoadConfig`, so its
   problems are reported with the others.
2. Build `mailer.NewSMTP` and `mailer.NewQueue` in `app.open` and hand the queue to the modules in `Deps`.
   Run the queue's `Run` as a `lifecycle` component in `cmd/server` beside the HTTP server, with a drain
   timeout inside the shutdown budget of `HTTP_SHUTDOWN_TIMEOUT` and one second more. The drain ends once the
   queue is empty; mail a request in flight hands over after that is dropped and logged (see the limits below):

   ```go
   sender := mailer.NewSMTP(a.cfg.Mail)
   a.mail = mailer.NewQueue(sender, a.log, a.cfg.Mail.QueueSize, a.cfg.Platform.HTTP.ShutdownTimeout)

   // MailQueue returns the component that sends queued mail and drains the queue once its context ends.
   func (a *App) MailQueue() lifecycle.ComponentFunc { return a.mail.Run }
   ```

   `cmd/server` runs it with the rest: `application.Run(ctx, application.HTTPServer(), application.MailQueue())`.
3. A module sends mail through a port of its own, in its own words
   (`Notifications.SendVerification(ctx, to, code)`), implemented in `gateway/mail/` over `mailer.Enqueuer`.
   The templates live in that gateway, so the use case never builds a message. `newModules` in
   `internal/app/modules.go` hands the `Enqueuer` to the module's `Deps`.
4. Tests hand the gateway a `mailer.Recorder` and read what it kept with `Messages`; use case tests mock the
   port as usual.
5. For local development, run Mailpit in `deployment/compose.yml`: it keeps every message instead of
   delivering it, in an inbox at `http://localhost:8025`. Bind its ports to `127.0.0.1`, so neither the inbox
   nor its SMTP port is reachable from the network:

   ```yaml
   services:
     api:
       environment:
         MAIL_SMTP_ADDR: mailpit:1025
     mailpit:
       image: axllent/mailpit:v1.27
       ports: ["127.0.0.1:1025:1025", "127.0.0.1:8025:8025"]
   ```

   An API run on the host reaches it at the default `localhost:1025`.
6. Add the `MAIL_*` variables to `.env.example` and the configuration table in `README.md`, as for every
   setting the application reads.

The queue holds its messages in memory. A message it still holds when the process dies is lost; one it still
holds when the drain timeout ends, or that a request in flight hands over during shutdown after the drain has
ended, is dropped and logged. Mail that must not be lost goes through the outbox instead (see
[Events and the outbox](#events-and-the-outbox)), whose relay sends it and marks the row sent only once the
`Sender` succeeds.

The [standard example](../README.md#examples) wires the mailer:
[internal/app/app.go](https://github.com/snykk/go-rest-boilerplate/blob/standard-blog/v0.6.1/internal/app/app.go)
builds the queue and returns it as the `MailQueue` component that `cmd/server` runs, and
[gateway/mail](https://github.com/snykk/go-rest-boilerplate/tree/standard-blog/v0.6.1/internal/modules/identity/gateway/mail)
in the `identity` module writes its messages from templates and queues them.

## Events and the outbox

*In core: the in-process bus; pattern: the outbox.* Events let a module react to another one without depending
on it. `article` shows the publishing side: it announces `ArticleDeleted` after a delete.

- The publishing module declares its events in `contract/`, with standard library types only:
  `type ArticleDeleted struct{ ID string; At time.Time }`.
- The publisher's use case publishes through a port in its `ports.go` (`ArticleEvents`), which a gateway
  (`gateway/eventbus/`) implements over the bus in `internal/platform/events`. The publisher never imports the
  subscriber.
- The subscribing module's `transport/event/` holds the handler, which calls the module's use cases like an
  HTTP handler does; it is the only package of the subscriber that names the publisher's `contract/`. Its
  `module.go` offers a method that subscribes it, and `internal/app/modules.go` calls that method at start-up,
  before the server runs: `featureModules.comment.Subscribe(bus)`, where `Subscribe` calls the `transport/event` package's
  own `Subscribe(bus, useCases)`, which calls `events.Subscribe(bus, "comment.article-deleted", h.articleDeleted)`.
- `Publish` runs the handlers of the event's exact type in the publisher's goroutine, each in a span of its own,
  with the publisher's context: its deadline and cancellation apply to the handler. The type must be concrete;
  a handler subscribed to an interface type never runs. A handler's failure is logged at `ERROR`: an error
  as `event handler failed`, with the handler's name, the event's type, `error` and, when the error carries
  a stack that `errstack` recorded, `error_stack`; a panic as `event handler panicked`, with the handler's
  name, the event's type, `panic` and `stack`. Neither stops anything, so the next handlers still run and
  the publisher's answer does not depend on its subscribers. Handlers run on every publishing goroutine at
  once, so they are safe for concurrent use.
- Delivery is at most once. An event is lost if the process stops between the change and its handlers, and
  also when a handler fails, for example because the client went away and cancelled the request's context:
  nothing retries it. Handlers are idempotent, and a subscriber that must not act on stale data checks it, as
  a comment module checks that the article still exists before it shows a comment. An event that must not be
  lost goes through the outbox below.
- An event that must not be lost, such as one bound for a queue, goes into the module's outbox table, such as
  `article_outbox`, in the same unit of work as the change. The relay, a component of `cmd/server` in
  `<module>/transport/event/`, publishes the waiting rows and marks them sent (see
  [Background work](#background-work)). A relay can send a row twice, so subscribers ignore an event ID they
  have handled.

The [standard example](../README.md#examples) adds the subscribing side on the in-process bus: a
[handler of `ArticleDeleted`](https://github.com/snykk/go-rest-boilerplate/blob/standard-blog/v0.6.1/internal/modules/comment/transport/event/article_deleted.go)
in the `comment` module removes the deleted article's comments.

The [advanced example](../README.md#examples) adds the outbox. Its `order` module
[writes its events](https://github.com/snykk/go-rest-boilerplate/blob/advanced-ecommerce/v0.6.3/internal/modules/order/gateway/postgres/events.go)
in the [unit of work](https://github.com/snykk/go-rest-boilerplate/blob/advanced-ecommerce/v0.6.3/internal/modules/order/gateway/postgres/unit_of_work.go)
of the change they announce, a relay publishes them to Redis Streams, and
[the `inventory` module's consumer](https://github.com/snykk/go-rest-boilerplate/blob/advanced-ecommerce/v0.6.3/internal/modules/inventory/transport/event/consumer.go)
applies them to the stock. An
[inbox](https://github.com/snykk/go-rest-boilerplate/blob/advanced-ecommerce/v0.6.3/internal/platform/inbox/inbox.go)
skips an event that was applied before. Redis Streams, the outbox and the inbox are that example's choices,
made for what they teach: a monolith whose events stay in one Postgres is often served by less, as
[its README](https://github.com/snykk/go-rest-boilerplate/blob/advanced-ecommerce/v0.6.3/README.md#examples-advanced-ecommerce)
explains.

## Cross-cutting concerns at the use-case boundary

*Pattern.* HTTP middleware logs, measures and traces requests, but a job or a gRPC call never passes through
it. When a module gains a second way in, put those concerns around its use cases, once for every transport.

A transport depends on the methods it calls, not on `*usecase.ArticleUsecase` itself, so a decorator with the same
methods fits in between. It lives in the module root, next to `module.go`, which may import platform
packages:

```go
// observed wraps the article use cases with a span per call.
type observed struct {
	next   *usecase.ArticleUsecase
	tracer trace.Tracer
}

func (o observed) Publish(ctx context.Context, id string) (usecase.ArticleView, error) {
	ctx, span := o.tracer.Start(ctx, "article.Publish")
	defer span.End()

	return o.next.Publish(ctx, id)
}
```

- `New` passes the decorator to every transport in place of the service.
- A decorator changes no behaviour: it returns exactly what the use case returns.
- The access record exists only for HTTP requests, and `httpserver.AddLogAttrs` does nothing outside one. A
  job or a consumer writes its own records, such as one per run or per message with its outcome and its
  error, from the component or from a decorator.
- A module with many use cases can move to one handler type per use case, wrapped by generic decorators, as the
  Wild Workouts example does. The core keeps one use case type per aggregate until a module needs more.

## Queries and read models

*Pattern.* `List` loads whole entities through the repository. That is enough while a list shows what one
entity holds. When a screen or a report needs another shape (fields from several tables, totals, a search),
serve it from a read model instead:

- The use case declares a query port in `ports.go` that returns the read model itself, such as
  `ArticleSummaries.Search(ctx, query) ([]ArticleSummary, int, error)`, and returns it as its output. No entity is
  loaded, so no rule runs and nothing can be changed by mistake.
- The gateway implements the port with SQL that selects only what the read model needs. It reads the
  module's own tables, never another module's.
- Transports receive output models such as `usecase.ArticleView`, never entities, so moving a query to a read
  model changes no transport.

## Caching

*Pattern.* A cache wraps a port, so the use cases and their tests do not change. In `gateway/cache/`:

```go
// ArticleRepo is an ArticleRepository that serves ByID from a cache and passes every other call on.
type ArticleRepo struct {
	usecase.ArticleRepository
	cache Cache
}
```

`module.go` wraps the Postgres repository with it. Entries expire after a short time, and the write methods
remove the entries they change. A cache client, such as Redis, is a platform package that `app.open` opens
and closes like the database pool. Measure first: Postgres answers a
lookup by primary key in well under a millisecond.

In the [advanced example](../README.md#examples), the `catalog` module's
[gateway/cache](https://github.com/snykk/go-rest-boilerplate/blob/advanced-ecommerce/v0.6.3/internal/modules/catalog/gateway/cache/product_repo.go)
caches the reads of products this way, over the platform package
[cache](https://github.com/snykk/go-rest-boilerplate/blob/advanced-ecommerce/v0.6.3/internal/platform/cache/cache.go),
where a failure of Redis counts as a miss.

## External APIs

*Package in core, not wired.* The use case declares what it needs as a port, in its own words
(`Payments.Charge`), and `gateway/<provider>/` implements it over the provider's API with a client of
`internal/platform/httpclient`. Each attempt has a timeout and a span, and each call one log record.

- The module's `config.go` reads the client's settings under a prefix of its own, and `module.go` builds the
  client:

  ```go
  call, err := httpclient.LoadConfig(source, "PAYMENT_CALL_") // PAYMENT_CALL_TIMEOUT, _RETRIES and _BACKOFF

  client := httpclient.New(config.Call, deps.Log,
  	deps.Telemetry.TracerProvider, deps.Telemetry.MeterProvider, deps.Telemetry.Propagator)
  ```

- **Retries are the caller's choice.** `client.Do(request, true)` sends the request again, with backoff, after
  a network error, a timeout or a 502, 503 or 504. Pass `true` only for a call that has the same effect when
  it is made twice: a `GET`, or a `POST` with the provider's idempotency key.
- **Secrets go in a header, the body or the query**, which stay out of the spans, the log records and the
  errors. The path does not.
- The gateway turns the provider's errors into the module's own, as the Postgres gateway does with driver
  errors.
- The base URL and the credentials are module settings.
- Tests: the use case against a mock of the port, the gateway against an `httptest.Server`.

The [advanced example](../README.md#examples) calls a payment provider this way:
[gateway/fakepay](https://github.com/snykk/go-rest-boilerplate/blob/advanced-ecommerce/v0.6.3/internal/modules/payment/gateway/fakepay/provider.go)
in the `payment` module, with the payment's ID as the idempotency key.

## Logs of a request

*In core.* `httpserver.AccessLog` writes one record, `http request`, after each request: its route, path,
status and duration, its query and body redacted by key, the problem's `code` and invalid fields, the
caller's `user_id` and, for an unexpected error, `error` and `error_stack`. The README's
[Observability](../README.md#observability) section lists every attribute, the levels and the redaction
rules. A request is found by its `request_id`, and its record tells who sent it, with what data, and where
it failed.

What a module adds:

- **An attribute of its own**, such as the order a request works on. A handler, a middleware or a gateway
  adds it to the request's record:

  ```go
  httpserver.AddLogAttrs(ctx, slog.String("order_id", order.ID))
  ```

  A later attribute with the same key replaces an earlier one, and one with a key the access record writes
  itself, such as `status`, or the logger adds, such as `request_id` or the `service`, `version` and `env`
  every record carries, is dropped. A use case imports no platform package, so the handler adds what the use
  case returns, such as the ID of what it created.
- **A step's data**, when the steps of a use case are worth following: the use case takes a `*slog.Logger`
  in its deps and logs the step at `DEBUG` through the `…Context` methods, such as
  `u.log.DebugContext(ctx, "stock reserved", slog.Int("quantity", quantity))`. The record carries the
  request's `request_id`, and `LOG_LEVEL=debug` or `PUT /admin/log-level` shows it while an incident lasts.
- **A module's own secret keys.** When a module's request body holds a secret under a key that no secret
  word names, such as a verification `code`, the module declares the key with a method on its `Module`:

  ```go
  // RedactKeys returns the keys of the module's request bodies whose values are secrets though no secret
  // word of logger.SecretKey names them: the verification code. A request log redacts them as it redacts the
  // keys of LOG_REDACT_KEYS. It returns a new slice on each call.
  func (m *Module) RedactKeys() []string {
  	return []string{"code"}
  }
  ```

  `internal/app/handler.go` adds the module's keys after those of `LOG_REDACT_KEYS`, in the
  `httpserver.RequestData` it gives `httpserver.AccessLog`:

  ```go
  RedactKeys: slices.Concat(config.Platform.Log.RedactKeys, featureModules.identity.RedactKeys()),
  ```

  `slices.Concat` copies, so the configuration's slice is not changed. The module owns the knowledge: an
  operator could forget a `LOG_REDACT_KEYS` entry, and the API is not renamed around the log. The record's
  own `code`, the problem's code, is not request data and stays readable. In the
  [standard example](../README.md#examples), the `identity` module's
  [module.go](https://github.com/snykk/go-rest-boilerplate/blob/standard-blog/v0.6.1/internal/modules/identity/module.go)
  declares its `code`, and
  [internal/app/handler.go](https://github.com/snykk/go-rest-boilerplate/blob/standard-blog/v0.6.1/internal/app/handler.go)
  adds it.
- **The origin of an error.** A gateway wraps the infrastructure errors it meets, such as a failed query,
  with `errstack.Wrap(err, "<operation>")`, as `article`'s Postgres gateway does in `translate`. The message
  names the operation, never a value: `error` is written as it is, never redacted. The first wrap records the
  stack, and the transport's `errors.go` hands an error it cannot map to `httpserver.RecordError`, which
  writes `error` and `error_stack` into the request's record, from the gateway up through the use case and
  the handler, without the frames of the HTTP middleware (`httpserver`, `auth`). A domain error, such as
  `domain.ErrNotFound`, stays a plain sentinel: it answers 4xx and needs no stack. An event handler returns
  its error, and the bus writes it with its `error_stack` in a record of its own, `event handler failed`,
  which carries the publishing request's `request_id`. The bus never fails the publisher, so the request's
  own record does not show the handler's error.

## Tracing with OpenTelemetry

*In core.* `internal/platform/telemetry` builds the tracer provider and the W3C propagator, and
`internal/app` wires them:

- every request continues the caller's `traceparent` and gets a span named after its route;
- every SQL query is a child span named after its operation, without its arguments (`database.WithTelemetry`);
- every log record carries `trace_id` and `span_id`, and a request without `X-Request-ID` uses the trace ID,
  so requests that continue one caller's trace share a request ID and differ by span ID;
- spans are exported over OTLP/HTTP when `OTEL_EXPORTER_OTLP_ENDPOINT` is set, and flushed on shutdown.

What a project adds when it needs it:

- **Spans around use cases**, for work that does not start with an HTTP request: a decorator (see
  [Cross-cutting concerns](#cross-cutting-concerns-at-the-use-case-boundary)) that starts a span from
  `otel.Tracer("<module>")`. `app.New` installs the telemetry as OpenTelemetry's global providers, so
  `otel.Tracer` and `otel.Meter` work anywhere.
- **Outgoing calls:** a gateway's HTTP client uses `otelhttp.NewTransport`, so the trace continues in the
  service it calls.
- **Jobs and consumers:** a job starts a span per item, continuing the trace a message carries in its headers
  through `Providers.Propagator`.

## Metrics

*In core.* The meter provider of `internal/platform/telemetry` pushes metrics over OTLP/HTTP to the
collector at `OTEL_EXPORTER_OTLP_ENDPOINT`, every `METRICS_EXPORT_INTERVAL`. Metrics and traces describe the
process alike: service, version, environment, host name and a `service.instance.id` of its own, so the series
of two replicas never merge; `OTEL_RESOURCE_ATTRIBUTES` adds attributes and may set the instance ID. Without
code in the modules it records:

- `http.server.request.duration` and the body sizes, by method, status and `http.route`, the route pattern the
  `Router` adds, never the raw path. The meter provider drops `server.address` and `server.port`, which come
  from the `Host` header a client sends;
- `db.client.operation.duration`, by SQL operation, and the `pgxpool.*` statistics of the pool;
- the Go runtime's goroutines, memory and garbage collection.

What a project adds when it needs it:

- **Business metrics**, such as articles published, in a decorator around the use cases (see
  [Cross-cutting concerns](#cross-cutting-concerns-at-the-use-case-boundary)), with an instrument from
  `otel.Meter("<module>")`. Attributes have few values: a status or an outcome, never an ID.
- **A metrics backend.** The collector decides where metrics go: point an exporter in
  `deployment/otel-collector.yaml` at Prometheus (remote write), Grafana Mimir or a vendor. The service does not
  change.
- **Scraping instead of pushing**, when a platform only scrapes: the collector's `prometheus` exporter
  serves `/metrics` for it, so the service still only pushes.

## Rate limits and idempotency keys

*Pattern.* Both are middleware on the route groups that need them, in `internal/app/routes.go`.

- **Rate limits** key on the caller's ID, or on `httpserver.ClientIP`, which believes `X-Forwarded-For` only
  from trusted proxies. Replicas share one limit through a shared store such as Redis. Answer 429
  `rate_limited` with a `Retry-After` header.
- **Idempotency keys** make a retried `POST` safe. Store the key, a hash of the request and the response;
  answer a repeated key with the stored response, 409 while the first request with the key is still running,
  and 422 when the key comes back with a different request.
- **Browsers on another origin** send and read only the headers that CORS names, so a page there can neither
  send a key nor read when to try again until `internal/app/handler.go` adds them to the core's policy:

  ```go
  httpserver.CORS(config.Platform.HTTP.CORSAllowedOrigins,
  	httpserver.WithAllowedHeaders("Idempotency-Key"),
  	httpserver.WithExposedHeaders("Retry-After"),
  ),
  ```

The [advanced example](../README.md#examples) has both as platform packages on Redis,
[ratelimit](https://github.com/snykk/go-rest-boilerplate/blob/advanced-ecommerce/v0.6.3/internal/platform/ratelimit/ratelimit.go) and
[idempotency](https://github.com/snykk/go-rest-boilerplate/blob/advanced-ecommerce/v0.6.3/internal/platform/idempotency/idempotency.go),
which its
[internal/app/routes.go](https://github.com/snykk/go-rest-boilerplate/blob/advanced-ecommerce/v0.6.3/internal/app/routes.go)
puts on the route groups: limits per client address and per customer, and keys on the checkout and the
payment. While Redis is down, requests pass the limits, but one that needs a key is answered 503.

## Multi-tenancy

*Pattern.* The tenant comes from the credentials, never from a value the client sets on its own.

- Add `TenantID` to `auth.Principal`, and set it in the `Authenticator`.
- Handlers pass it in the use case input; repositories filter every query by it, and every unique index
  includes it.
- For a stronger guarantee, Postgres row-level security can enforce the filter: set the tenant at the start
  of each transaction with `set_config('app.tenant_id', $1, true)`.

## Feature flags

*Pattern.* A use case that behaves differently under a flag declares a port for it in `ports.go`
(`Flags.Enabled(ctx, name) bool`), and a gateway reads the flag from its source: a setting, a table or a flag
service. Tests set the flag through the mock, so both behaviours are covered. Delete the flag and its port
when the rollout ends.

## Another transport

*Pattern.* A gRPC API, or any other transport, is one more adapter beside `transport/rest/`.

- `<module>/transport/grpc/` calls the same use cases; the layer rules for `transport/` apply to it.
- The `.proto` files live in `api/proto/`, next to the OpenAPI document.
- The gRPC server is a component that `App` returns beside `HTTPServer`, and `application.Run` runs both. Interceptors
  do the work of the middleware: request IDs, logging, recovery, and authentication that produces the same
  `auth.Principal`.

## Moving a module into its own service

*Pattern.* The module rules keep this move small. A module that others call already exposes only its
`contract/` and `api.go`, and owns its tables.

1. The new service serves the module's use cases over HTTP or gRPC, with the module's tables moved to its own
   database.
2. Each consumer's `gateway/<provider>/` calls that API instead of `api.go`. The consumers' use cases do not
   change.
3. Events that crossed the in-process bus go through the outbox and a queue.
