# Changelog

All notable changes to go-rest-boilerplate, newest first. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/): each release groups its changes under Added,
Changed, Removed and Fixed, in that order. Versions follow [Semantic Versioning](https://semver.org/) with a
`v` prefix.

Each version is an annotated git tag on `master`. Merging a release's pull request tags its merge commit, and
the release workflow publishes the version's section below as the GitHub Release notes. An example line
records its releases in `CHANGELOG.<line>.md`, tagged `<line>/vX.Y.Z`; [RELEASING.md](RELEASING.md) describes
the flow.

## Versioning guide

Before v1.0.0:

- **MINOR** (`v0.4.0`): new capabilities, and any change to the layout or the rules that a project built on
  the boilerplate follows.
- **PATCH** (`v0.3.1`): fixes only, in the code, the tests or the documents, and changes to the
  repository's tooling, such as CI or the release workflow.

## Unreleased

Changes on `master` that are not in a release yet.

## [v0.8.0] - 2027-01-02

The eleventh release brings three platform packages that the advanced example proved: scheduled jobs that run on
one replica at a time, the leases under them, and an HTTP client for external APIs that keeps its secrets out of
traces and logs. The core wires none of them, so a project that needs none has nothing to change.

### Added

- **An HTTP client for external APIs**: `internal/platform/httpclient`, from the advanced example, sends a
  service's outgoing calls with a timeout per attempt, retries with backoff for the calls the caller marks
  idempotent, a client span per request that carries the trace on, and one log record per call. The request's
  query, headers and bodies, where a provider takes its secrets, stay out of the spans, the log and the
  errors. `docs/extending.md` shows how a module builds one.
  ([61e32fb](https://github.com/snykk/go-rest-boilerplate/commit/61e32fbb765328beb044b268a225b0a46ce5b8a1))
- **Scheduled jobs that run on one replica**: `internal/platform/cron`, from the advanced example, runs each
  job every interval on the replica that holds its lease, which `internal/platform/lease` keeps in Postgres. A
  run has a span, a timeout and panic recovery, and is counted in `cron_runs_total`. The core has no job, so
  it neither creates the table `leases` nor reads `LEASE_TTL`; `docs/extending.md` shows how the first job
  wires them, and what to keep in mind for work due once a day.
  ([60c387e](https://github.com/snykk/go-rest-boilerplate/commit/60c387efd85fb5ec9c61fff4c9e5d8ed6626dbd9),
  [05df085](https://github.com/snykk/go-rest-boilerplate/commit/05df0851b9223933885f52efde039618064fed89))

## [v0.7.0] - 2027-01-01

The tenth release lets an API add its own headers to the CORS policy: a page on another origin can then send
an `Idempotency-Key` or read `Retry-After` without a copy of the policy. A project that adds none has nothing
to change. The examples hub shows both example lines as their newest releases are.

### Added

- **CORS headers of an API's own**: `httpserver.CORS` takes the options `WithAllowedHeaders` and
  `WithExposedHeaders`, which add to the headers a browser on another origin may send and read, such as
  `Idempotency-Key` and `Retry-After`. Without them the policy is what it was, and no option takes a header
  away or allows credentials. `docs/extending.md` shows the call.
  ([e86fe49](https://github.com/snykk/go-rest-boilerplate/commit/e86fe49fed8d967929cd52f6ab0d4a6e3e3b9c15))

### Changed

- **The examples hub shows both lines as they are now**: the README's Examples section lists the modules
  `report` and `review` of `examples/advanced-ecommerce`, and what follows a payment there: delivery,
  cancelling and refunds. The links of the README and the guides lead to `standard-blog/v0.6.1` and
  `advanced-ecommerce/v0.6.3`. `docs/extending.md` also counts the inbox among that example's choices, beside
  Redis Streams and the outbox.
  ([fc1ef94](https://github.com/snykk/go-rest-boilerplate/commit/fc1ef94d76596a8bc2c2a41f0db2cb1abf7a8c65))

## [v0.6.1] - 2026-12-29

The ninth release closes a vulnerability in `golang.org/x/net` and makes the next one harder to miss: the
security scans also run when a release branch is pushed, and every week on each example line. A validation
problem names a nested field by its path and no longer repeats a map's key, the documented commands run in
zsh, and the examples hub lists `examples/advanced-ecommerce`, whose code the extension guide now links.

### Changed

- **Security scans that come earlier and reach every line**: `govulncheck` and `gosec` also run when a
  release branch is pushed, before its pull request exists, and the weekly run scans every example line beside
  `master`. The workflow can run by hand: `gh workflow run security.yml`.
  ([215e8d4](https://github.com/snykk/go-rest-boilerplate/commit/215e8d4a793b9d673d5d8601f3535dc506ad29ae))
- **The examples hub lists both lines**: the README's Examples section adds `examples/advanced-ecommerce`, and its
  learning path goes from the core to the standard and then the advanced example. `docs/extending.md` links its
  patterns for background work, the outbox, caching, external APIs, rate limits and idempotency keys to the
  code of `advanced-ecommerce/v0.6.0`, and the links to the standard example move to `standard-blog/v0.6.0`.
  ([a7ff18b](https://github.com/snykk/go-rest-boilerplate/commit/a7ff18b7e8a85d018a312d7f6a9e1f79757f57bf))

### Fixed

- **A vulnerable dependency**: `golang.org/x/net` moves from v0.62.0 to v0.64.0, past
  [GO-2026-7052](https://pkg.go.dev/vuln/GO-2026-7052), an excessive use of CPU in `ReverseProxy`, and
  `golang.org/x/crypto` follows to v0.60.0.
  ([afae391](https://github.com/snykk/go-rest-boilerplate/commit/afae391f48e7c7d2a6ac31bfd5265652ffb11816))
- **Validation problems that name nested fields**: `field` is now the path of the field in the body, such as
  `address.city` or `items[1].quantity`, instead of its last name alone, which two fields could share. An
  invalid entry of a map is reported under the map's name, so its key, a submitted value, no longer reaches
  the response or the log. A field at the top of the body keeps its name.
  ([3501603](https://github.com/snykk/go-rest-boilerplate/commit/3501603904b12600609c86d1a7a090e90f3e9c7d))
- **Commands that run in zsh**: the commands of the README, RELEASING and the migrations guide carry no comment
  behind them. An interactive zsh, the default shell of macOS, takes such a comment as arguments, so
  `cp .env.example .env` failed and `make test` ended in an error.
  ([bca6ba7](https://github.com/snykk/go-rest-boilerplate/commit/bca6ba7c29b08be3010d48d929b4a83a5f5377ba))

## [v0.6.0] - 2026-12-05

The eighth release shows where an error came from on the two paths that still lost it:
`database.InTransaction` runs a gateway's transaction and wraps a failed begin or commit with its stack, which
the article module's updates now use, and the event bus's record of a failed handler carries the error's
stack. The examples hub follows `standard-blog/v0.5.0`, the guide shows how a module declares its own secret
keys, and RELEASING describes a sync whose line must adapt.

### Added

- **Transactions that report where they failed**: `database.InTransaction(ctx, db, operation, fn)` runs a
  gateway's transaction, or a savepoint on a transaction. A failed begin or commit comes back wrapped with
  `errstack` under the operation's name, so the request's record shows `error_stack` from the gateway, and the
  errors `fn` returns come back unchanged. The Units of work guide, the module guide and AGENTS.md use it.
  ([5205fc5](https://github.com/snykk/go-rest-boilerplate/commit/5205fc58e186def05ecf2871330e3ce46546e690),
  [04fee28](https://github.com/snykk/go-rest-boilerplate/commit/04fee283d24171b13de3ffad39bf77c04759bc53))
- **A module's own secret keys**: `docs/extending.md` shows how a module declares the keys of its request
  bodies that hold a secret no secret word names, such as a verification `code`, and how the application adds
  them to the access record's redaction.
  ([f76ba1f](https://github.com/snykk/go-rest-boilerplate/commit/f76ba1f7ff988bc6669d292c9ed66dc9091bd4c3))

### Changed

- **A failed event handler's record shows where the error came from**: `event handler failed` carries
  `error_stack`, the frames `errstack` recorded where a gateway first wrapped the error, up through the
  handler, the bus and the code that published the event; an error without a stack gets none.
  ([d9105dd](https://github.com/snykk/go-rest-boilerplate/commit/d9105ddd09ec9590052a5c8c1ed864ca2cd1824b),
  [1939d0b](https://github.com/snykk/go-rest-boilerplate/commit/1939d0bda2ea51287bc62bb9e027e787b2360c91))
- **The examples hub follows `standard-blog/v0.5.0`**: the README's Examples row says the line is built on
  `v0.5.0` and shows its request logs, and the links of the README and the guides point at
  `standard-blog/v0.5.0`.
  ([dd37e2a](https://github.com/snykk/go-rest-boilerplate/commit/dd37e2adba8a0c0a71313bbd919405d522f4dbe9))
- **RELEASING describes a sync that adapts the line**: when a line must change with a release of `master`, a
  `chore/sync-vX.Y.Z` topic merges the tag once, and the topics that adapt the line merge it into themselves.
  ([5575529](https://github.com/snykk/go-rest-boilerplate/commit/55755298f787233f558fb5fbb2c0612a49567709))

### Fixed

- **A failed transaction of an article update shows where it failed**: `ArticleRepo.Update`, behind the
  update and publish endpoints, runs in `database.InTransaction`, so a begin or commit failure is logged with
  its `error_stack`.
  ([61766fc](https://github.com/snykk/go-rest-boilerplate/commit/61766fc0e36d30d55b31f32c40f6c20a2699389e))

## [v0.5.0] - 2026-12-03

The seventh release makes a failing request traceable from its logs: each request's record carries its path,
query and redacted JSON body, the caller, the problem code, the fields that failed validation and, for an
unexpected error, the stack from the gateway that met it up through the use case that called it, while the
log level alone decides what is written, with refused requests now at `WARN`. The README's project structure
and AGENTS.md's map also list every platform package and workflow.

### Added

- **Request data in the access record**: each request's record carries its path, its query and its JSON body,
  with secret keys redacted at any depth and the body cut at `LOG_BODY_MAX_BYTES`, the caller's `user_id`, the
  problem's `code` and, for a validation problem, the `field` and `rule` of each invalid field, at most 20, as
  `errors`; `LOG_REDACT_KEYS` names more keys to redact, and code on a request's path adds attributes with
  `httpserver.AddLogAttrs`.
  ([cdcf99e](https://github.com/snykk/go-rest-boilerplate/commit/cdcf99ed9c162a460dadec4917fdbc6247d55e30),
  [e9b4827](https://github.com/snykk/go-rest-boilerplate/commit/e9b4827b565df4687267def9afa78780d3cd16d7),
  [948e634](https://github.com/snykk/go-rest-boilerplate/commit/948e634d8d090ebcf5725c08ee20e6cce4c4fc27),
  [e881684](https://github.com/snykk/go-rest-boilerplate/commit/e881684041bf9c424f05c7ac7c8ad0a559427f97))
- **The origin of an unexpected error**: `internal/platform/errstack` records the stack where a gateway wraps
  an infrastructure error, and the request's record shows it as `error_stack`, from the gateway up through the
  use case that called it.
  ([1af5aa7](https://github.com/snykk/go-rest-boilerplate/commit/1af5aa7c54c628d082de5e6b5e0a64e5b6356a99),
  [45af37d](https://github.com/snykk/go-rest-boilerplate/commit/45af37d0e0fd156b3f253f34800f205aea15f49b))

### Changed

- **A 4xx response is logged at `WARN`**, so each level means one thing: `debug` everything, `info` every
  request but the health probes, `warn` refused requests and server errors, `error` server errors.
  ([e9b4827](https://github.com/snykk/go-rest-boilerplate/commit/e9b4827b565df4687267def9afa78780d3cd16d7))
- **An unexpected error and a panic join the request's record**: `httpserver.RecordError` replaces the
  transports' own error records and `auth.Authenticate`'s `authentication failed` record, whose error now
  appears in the access record, and `Recover` writes the panic into the access record.
  ([e9b4827](https://github.com/snykk/go-rest-boilerplate/commit/e9b4827b565df4687267def9afa78780d3cd16d7),
  [948e634](https://github.com/snykk/go-rest-boilerplate/commit/948e634d8d090ebcf5725c08ee20e6cce4c4fc27),
  [45af37d](https://github.com/snykk/go-rest-boilerplate/commit/45af37d0e0fd156b3f253f34800f205aea15f49b))
- **AGENTS.md's logging rules**: the access record carries the request's data, a use case may log a step's
  data at `DEBUG`, and logs hold personal data whose readers and retention the operator limits. SECURITY.md's
  scope no longer counts a submitted value in a log record.
  ([d2a1a94](https://github.com/snykk/go-rest-boilerplate/commit/d2a1a943b30cbbe331555654f8e6c51293c750a6))
- **`httpserver.AccessLog` takes the request data settings**: a third parameter, `httpserver.RequestData`,
  carries `LOG_BODY_MAX_BYTES` and `LOG_REDACT_KEYS`, so a project that calls `AccessLog` itself passes it.
  ([e9b4827](https://github.com/snykk/go-rest-boilerplate/commit/e9b4827b565df4687267def9afa78780d3cd16d7))

### Fixed

- **The project map lists every platform package and workflow**: the README's project structure names
  `random`, `auth/jwt`, `password`, `mailer` and `errstack`, and AGENTS.md's map names
  `workflows/examples.yml`.
  ([4e75205](https://github.com/snykk/go-rest-boilerplate/commit/4e752050d73f0635959133b3e214bf7062a05caf))

## [v0.4.2] - 2026-11-29

The sixth release makes `master` the entry point to its example lines: the README's Examples section lists
them with the learning path from the core, the extension guide and the module guide link to the standard
example's code for units of work, sign-in, email, events and calls between modules, and a weekly workflow
fails when a line would no longer merge `master` cleanly and warns when it lags behind `master`'s newest
version.

### Added

- **An examples hub**: the README's Examples section lists the example lines, starting with
  `examples/standard-blog`, and the learning path from `master`; `docs/extending.md` and
  `internal/modules/README.md` link to the standard example's code for units of work, sign-in, email, events
  and calls between modules.
  ([6bb7ff6](https://github.com/snykk/go-rest-boilerplate/commit/6bb7ff65022e75f20a404ac7f1e254f429eb1a43),
  [5399945](https://github.com/snykk/go-rest-boilerplate/commit/539994597aab28012031b36c7a95eddad8128f63))
- **A weekly merge check of the example lines**: a scheduled workflow fails when an example line would
  conflict with `master` and warns when one lags behind `master`'s newest version, so either is known before
  a sync is tried.
  ([32c0c1c](https://github.com/snykk/go-rest-boilerplate/commit/32c0c1cf8fc926fa082011147b5fd4f204c2c5d3))

## [v0.4.1] - 2026-11-28

The fifth release teaches the release tooling the example lines that grow beside master: a pull request from
`release/<line>/vX.Y.Z` merged into `examples/<line>` is tagged `<line>/vX.Y.Z` and published from that
line's own changelog, CI runs on those lines, and RELEASING.md describes how they are released and kept in
step with master. AGENTS.md also says which problem code a new module gives a refused value.

### Added

- **Releases of example lines**: a pull request from `release/<line>/vX.Y.Z` merged into `examples/<line>` is
  tagged `<line>/vX.Y.Z` and published from `CHANGELOG.<line>.md`, never as the latest release, and CI runs on
  the example lines ([RELEASING.md](RELEASING.md#example-lines)).
  ([e9dae49](https://github.com/snykk/go-rest-boilerplate/commit/e9dae4916b96ba48999b15e31851e05640828e1f),
  [d946274](https://github.com/snykk/go-rest-boilerplate/commit/d9462745d5f9fa6c073ede4d309855dd0658e99a))

### Changed

- **Tooling changes are patch releases**: the versioning guide counts a change to CI or the release workflow as
  a patch.
  ([d946274](https://github.com/snykk/go-rest-boilerplate/commit/d9462745d5f9fa6c073ede4d309855dd0658e99a))

### Fixed

- **The problem code of a refused value is documented**: AGENTS.md says a new module answers a value its domain
  refuses with 422 `validation_failed` naming the field, while `article` keeps its codes per field.
  ([cdbd32a](https://github.com/snykk/go-rest-boilerplate/commit/cdbd32af7c5eae60243560f71ee6a6376720faac))

## [v0.4.0] - 2026-11-28

The fourth release adds the platform packages a service needs to sign users in and to email them: HS256 access
tokens that plug into the authentication seam, bcrypt password hashing that takes as long for an unknown
account as for a known one, uniform random codes and URL-safe tokens, and an SMTP mailer with a bounded
background queue. Secret settings become a type that never prints, so a password, a token or a connection
string stays out of logs and formatted output, and the extension guide shows how to wire each package.

### Added

- **Secret settings that never print**: `config.Secret` holds a setting such as a password or a token, and
  `fmt`, `log/slog` and JSON never show its value: they show `[REDACTED]` for the secret itself or an exported
  field that holds it, and at most a pointer through an unexported field. Only `Reveal` returns the value.
  ([cbe2535](https://github.com/snykk/go-rest-boilerplate/commit/cbe253506210fc56d8e6ea827e089011d390c187))
- **Random codes and tokens**: `internal/platform/random` draws six-digit codes, each of the million equally
  likely, and 32-byte tokens in unpadded base64url from `crypto/rand`, for verification codes and reset or
  refresh tokens.
  ([a769d6a](https://github.com/snykk/go-rest-boilerplate/commit/a769d6af0c28f104aa14760875c94d67bed4ac20))
- **Password hashing**: `internal/platform/password` hashes and compares passwords with bcrypt at a configured
  cost, and `CompareDummy` makes a sign-in for an unknown account take as long as one with a wrong password.
  ([93d31fd](https://github.com/snykk/go-rest-boilerplate/commit/93d31fd2b2b2d750ac72145a42ad8cb1285ee6a1))
- **JWT access tokens**: `internal/platform/auth/jwt` signs HS256 tokens for a subject and its roles and
  verifies them as an `auth.Authenticator`, with the algorithm pinned and the expiry, subject, issuer and
  audience required; a secret shorter than 32 bytes or a missing issuer or audience stops the process at
  start-up. `docs/extending.md` shows how to mount it.
  ([77e65ec](https://github.com/snykk/go-rest-boilerplate/commit/77e65ecc3bc400b4771351154b43d8ef137a123b))
- **Email over SMTP**: `internal/platform/mailer` sends plain text or `multipart/alternative` with STARTTLS
  and PLAIN when configured, through a bounded in-memory queue that runs as a lifecycle component and logs
  only a message's kind; it refuses an address that could add SMTP parameters. `docs/extending.md` shows how
  to wire it.
  ([5c48c96](https://github.com/snykk/go-rest-boilerplate/commit/5c48c96e15343d92af1bba6b155f0f11b09f7932),
  [e8b4851](https://github.com/snykk/go-rest-boilerplate/commit/e8b48510a8e126093451c3a091f2db65f5b20220))

### Changed

- **`ADMIN_TOKEN` and `DATABASE_URL` are secrets**: `config.Admin.Token` and `config.Database.URL` are
  `config.Secret`, so code that sets them builds them with `config.NewSecret` and code that reads them calls
  `Reveal`.
  ([cbe2535](https://github.com/snykk/go-rest-boilerplate/commit/cbe253506210fc56d8e6ea827e089011d390c187))

## [v0.3.0] - 2026-11-27

The third release rebuilds go-rest-boilerplate as a minimal modular monolith on the standard library's
`net/http`: one reference module, `article`, in domain, use case, transport and gateway layers whose imports an
architecture test enforces, over small platform packages. Configuration comes from the environment with an
optional `.env`, errors are RFC 9457 problem documents, JSON bodies are decoded strictly, logs go through
`log/slog` with request and trace IDs and redaction, and Postgres is reached through pgx with units of work
and goose migrations embedded in a `migrate` command. Around it come OpenTelemetry traces and metrics pushed
over OTLP, an authentication seam with operator endpoints behind a static token, an in-process event bus, one
lifecycle that shuts the process down gracefully, a client IP read only through trusted proxies, OpenAPI
generated from annotations with Swagger UI, integration tests on testcontainers, a distroless image, a compose
stack, CI, a release workflow, guides for contributors and security reports, and an AGENTS.md that states the
rules for people and coding agents, on Go 1.26.

### Added

- **Modules with enforced layers**: each feature lives in `internal/modules/<name>` as domain, use case,
  transport and gateway packages, reaches another module only through its `contract/` and `api.go`, and
  `internal/archtest` fails `make test` on an import that breaks the rules of AGENTS.md.
  ([c0226f4](https://github.com/snykk/go-rest-boilerplate/commit/c0226f4e5eb856c4bc1ec08cafdf535b6cd13592))
- **The `article` module as the reference to copy**: drafts with unique slugs that are published once, use
  cases that return output models and declare their own ports, a Postgres repository with one file per
  method, and REST endpoints whose reads and changes sit on separate route groups, with drafts served only to
  the change group.
  ([9b22ec7](https://github.com/snykk/go-rest-boilerplate/commit/9b22ec7d336e060be07b664fc54bcee03055ea92),
  [ca0f069](https://github.com/snykk/go-rest-boilerplate/commit/ca0f0695f89e003ce019b05bd5b52b8d59a08e98),
  [649e55b](https://github.com/snykk/go-rest-boilerplate/commit/649e55b5928ec1daeab93d53cf2be568c7e6a644),
  [76fbe0d](https://github.com/snykk/go-rest-boilerplate/commit/76fbe0ded8304fe4613cde367413523901627aa0))
- **Configuration from the environment**: an optional `./.env` never overrides the environment, and every
  invalid or missing setting is reported at start-up in one error.
  ([6277694](https://github.com/snykk/go-rest-boilerplate/commit/62776945dee9c05c7c5eea88f17341a646584488))
- **Platform packages**: request IDs, a `log/slog` logger that adds the request and trace IDs and redacts
  secret-looking keys, build info stamped at build time, a UTC clock and UUIDv7 identifiers.
  ([c55692f](https://github.com/snykk/go-rest-boilerplate/commit/c55692f650ce5ae5482365eea9a00cd7c5c1f539))
- **Validation that never echoes a submitted value**, so a password or a token cannot reach a problem document
  or a log record.
  ([276e268](https://github.com/snykk/go-rest-boilerplate/commit/276e268c09adbbcb6e4ca74a835946e0d5f5e6d5))
- **An HTTP platform**: RFC 9457 problem documents with stable codes; strict JSON decoding that refuses unknown
  fields, trailing data and oversized bodies; request ID, access log, panic recovery, security headers, CORS
  and body limit middleware; a router over `ServeMux` that answers unknown paths and methods with problems;
  health and readiness handlers; graceful shutdown.
  ([051f4b1](https://github.com/snykk/go-rest-boilerplate/commit/051f4b14771fc40384840fac0a1c1110c4545e30),
  [3e69dce](https://github.com/snykk/go-rest-boilerplate/commit/3e69dce9e2475e0ce19ef02f4e3d16449999e0fc),
  [3acf85a](https://github.com/snykk/go-rest-boilerplate/commit/3acf85afa2bcba41c527c81f2c718eaa7a91091b))
- **Postgres through pgx**: a pool pinged before use, repositories on a `Querier` so that one repository runs
  alone or in a unit of work, goose migrations embedded in `cmd/migrate`, and a test harness with one
  container per test binary and a database per test.
  ([9e6a3dd](https://github.com/snykk/go-rest-boilerplate/commit/9e6a3dd5e13f213fb14e0a8cac0717ee80a53893))
- **One composition root and lifecycle**: `internal/app` builds the modules, the routes and the middleware,
  runs components such as the HTTP server and stops them within the shutdown timeout; `cmd/server` and
  `cmd/migrate`, and the OpenAPI document generated from annotations, served with Swagger UI.
  ([dcd2cc9](https://github.com/snykk/go-rest-boilerplate/commit/dcd2cc9ab49477fba5542ee1584b09c47d654c2c))
- **OpenTelemetry traces and metrics**, pushed over OTLP/HTTP when a collector is configured: spans and
  metrics per route and per query, and a compose profile with a Collector and Jaeger.
  ([8455da1](https://github.com/snykk/go-rest-boilerplate/commit/8455da186e4a0911ebfd211e9a7d80b06eaafa3a))
- **An authentication seam**: a principal in the request context, middleware that authenticates and checks
  roles on route groups, and operator endpoints under `/admin` behind `ADMIN_TOKEN`, starting with the
  runtime log level.
  ([0ee1cb1](https://github.com/snykk/go-rest-boilerplate/commit/0ee1cb17e8b61cd9dd89389f8acdd42d11078457))
- **An in-process event bus**, synchronous and at most once, with a span per handler; `article` announces
  `ArticleDeleted`, so other modules can react without `article` depending on them.
  ([1d8879e](https://github.com/snykk/go-rest-boilerplate/commit/1d8879e05d83d3ecda36493e333e6895d50c76d4))
- **Build and CI**: make targets, a distroless nonroot image with the version stamped in, a compose stack that
  migrates once before the API starts, and CI with lint, unit and integration tests under the race detector,
  and checks that the mocks and the OpenAPI document are generated.
  ([52cf8a1](https://github.com/snykk/go-rest-boilerplate/commit/52cf8a10cfc8da1c91cd6b8f48201cc9d8c2588f))
- **Guides for people and coding agents**: AGENTS.md with the rules, a README at each decision point, and
  `docs/extending.md`, which places the capabilities the core does not ship, such as background jobs, an
  outbox or caching.
  ([53ab1f2](https://github.com/snykk/go-rest-boilerplate/commit/53ab1f2e429d4c35ce70e37af2b70fd798cec668))
- **A release flow**: changes reach `master` through release branches and pull requests, with CI on both,
  and merging a release's pull request tags it and publishes its GitHub Release from this changelog
  ([RELEASING.md](RELEASING.md)).
  ([93e98a0](https://github.com/snykk/go-rest-boilerplate/commit/93e98a05756da2c911bb26e4a0a8cd477797475b),
  [c81418a](https://github.com/snykk/go-rest-boilerplate/commit/c81418a92606e7d0506e37b792be3fff50d5f0c4),
  [9079751](https://github.com/snykk/go-rest-boilerplate/commit/907975160d99203788b1e28bb7184c9e87fc7258))
- **Community files**: a code of conduct, a contributing guide, a security policy that takes reports through
  GitHub's private vulnerability reporting, issue forms for bugs and feature requests, and a pull request
  template.
  ([42d4757](https://github.com/snykk/go-rest-boilerplate/commit/42d47571d10cb939021cac70bb9dcab021de6b73),
  [c41864e](https://github.com/snykk/go-rest-boilerplate/commit/c41864eced42b0abee8a0cb1691aa301aa7ce407),
  [9652943](https://github.com/snykk/go-rest-boilerplate/commit/9652943cf35696b5e8f413a964f7f1dd543b0f85))

### Changed

- **The stack moved to the standard library and OpenTelemetry**: Gin gave way to `net/http`, zap to
  `log/slog`, sqlx to pgx, and Prometheus scraping to OpenTelemetry metrics pushed over OTLP. The Go version
  is 1.26.
  ([ba9956b](https://github.com/snykk/go-rest-boilerplate/commit/ba9956b6cd2449d37419de25d3ed27bd479ee927))

### Removed

- **The `users` and `auth` bounded contexts, Redis, the Ristretto cache and the seed command** leave the core,
  and `git checkout v0.2.0` shows the earlier structure.
  ([ba9956b](https://github.com/snykk/go-rest-boilerplate/commit/ba9956b6cd2449d37419de25d3ed27bd479ee927))

### Fixed

- **A forged `X-Forwarded-For` no longer changes the client IP**: the header is read only through the
  configured trusted proxies.
  ([3e69dce](https://github.com/snykk/go-rest-boilerplate/commit/3e69dce9e2475e0ce19ef02f4e3d16449999e0fc))
- **A submitted value never appears in a validation error or a log record.**
  ([276e268](https://github.com/snykk/go-rest-boilerplate/commit/276e268c09adbbcb6e4ca74a835946e0d5f5e6d5))
- **The image and compose start from environment variables alone**; a `.env` file is optional.
  ([6277694](https://github.com/snykk/go-rest-boilerplate/commit/62776945dee9c05c7c5eea88f17341a646584488))
- **Migrations run in version order**, from goose files with timestamped versions, instead of being ordered
  as strings.
  ([9e6a3dd](https://github.com/snykk/go-rest-boilerplate/commit/9e6a3dd5e13f213fb14e0a8cac0717ee80a53893))

## [v0.2.0] - 2026-05-08

The second release splits the business layer into users and auth bounded contexts over a self-contained
domain package, with one file per use case and request and response types at the use case boundary. Auth
now brings refresh tokens with rotation and revocation, OTP activation with lockout, login lockout, password
change, forgot, and reset, and an audit log. Around it come zap structured logging with request and trace
IDs, OpenTelemetry tracing of HTTP, Postgres, Redis, and the mailer, Prometheus metrics, health and readiness
probes, security headers, rate limiting, Swagger generated from handler annotations, an idempotent migration
runner, integration tests on real Postgres and Redis through testcontainers, a distroless multi-arch image,
and CI with golangci-lint, the race detector, integration tests, OpenAPI drift, govulncheck, and gosec, on
Go 1.25.

Its known issues are listed in its
[GitHub Release](https://github.com/snykk/go-rest-boilerplate/releases/tag/v0.2.0).

## [v0.1.0] - 2023-04-26

The first release of go-rest-boilerplate, a starting point for REST APIs in Go: a Gin server laid out in
Clean Architecture layers, with handlers, use cases, and repositories versioned under v1, over PostgreSQL
through sqlx. It covers registration, login with JWT access tokens, account activation by a six-digit OTP
sent through Gmail SMTP and kept in Redis, and the current user's profile behind the auth middleware, cached
in Ristretto, with logrus logging, CORS, migrations, seeding, a hand-written Swagger file, a Dockerfile with
docker-compose, and unit tests on testify mocks, on Go 1.19.

Its known issues are listed in its
[GitHub Release](https://github.com/snykk/go-rest-boilerplate/releases/tag/v0.1.0).

[v0.8.0]: https://github.com/snykk/go-rest-boilerplate/compare/v0.7.0...v0.8.0
[v0.7.0]: https://github.com/snykk/go-rest-boilerplate/compare/v0.6.1...v0.7.0
[v0.6.1]: https://github.com/snykk/go-rest-boilerplate/compare/v0.6.0...v0.6.1
[v0.6.0]: https://github.com/snykk/go-rest-boilerplate/compare/v0.5.0...v0.6.0
[v0.5.0]: https://github.com/snykk/go-rest-boilerplate/compare/v0.4.2...v0.5.0
[v0.4.2]: https://github.com/snykk/go-rest-boilerplate/compare/v0.4.1...v0.4.2
[v0.4.1]: https://github.com/snykk/go-rest-boilerplate/compare/v0.4.0...v0.4.1
[v0.4.0]: https://github.com/snykk/go-rest-boilerplate/compare/v0.3.0...v0.4.0
[v0.3.0]: https://github.com/snykk/go-rest-boilerplate/compare/v0.2.0...v0.3.0
[v0.2.0]: https://github.com/snykk/go-rest-boilerplate/compare/v0.1.0...v0.2.0
[v0.1.0]: https://github.com/snykk/go-rest-boilerplate/releases/tag/v0.1.0
