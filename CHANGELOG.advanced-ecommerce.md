# Changelog: advanced-ecommerce

> This e-commerce domain is a simulation built to show the architecture under realistic pressure: modules
> that call each other, events that must not be lost, background work, and failure paths. It is not a
> reference for a real store. Real commerce adds taxes, shipping rates and carriers, multiple currencies,
> fraud checks, PCI-compliant payment handling, returns logistics, and much more; none of that is modeled
> here, and the payment provider is a fake.

All notable changes to the advanced example line, go-rest-boilerplate built into an e-commerce service, newest
first. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/): each release groups its
changes under Added, Changed, Removed and Fixed, in that order.

Each release is an annotated git tag `advanced-ecommerce/vX.Y.Z` on `examples/advanced-ecommerce`: its minor
follows the `master` release the line is built on, and its patch counts the line's own releases. Merging a
release's pull request into the line tags its merge commit, and the release workflow publishes the release's
section below as the GitHub Release notes. The changes of `master` are in [CHANGELOG.md](CHANGELOG.md);
[RELEASING.md](RELEASING.md#example-lines) describes the flow.

## Unreleased

Changes on `examples/advanced-ecommerce` that are not in a release yet.

## [advanced-ecommerce/v0.8.0] - 2027-01-02

The sixth release of the advanced example builds it on master v0.8.0: the packages for scheduled jobs, leases and
calls to external APIs, which began here, are now the core's, and the store uses them in place of its own copies.
It answers as before, and an upgrade has nothing to run or to change.

### Changed

- **Built on master v0.8.0**: the line merges master's v0.8.0, whose changes [CHANGELOG.md](CHANGELOG.md)
  lists: the packages for scheduled jobs and for calls to external APIs, which came from this line.
  ([08b500e](https://github.com/snykk/go-rest-boilerplate/commit/08b500e458cf68a7373ce685894b6cdc5a8e1f6b))
- **`cron`, `lease` and `httpclient` are the core's**: the line uses master's versions of the three in place of
  its own, and keeps its migration of the table `leases`. The query of a URL that the store calls no longer
  reaches a span or an error, and `payment` gives its HTTP client the propagator that carries the trace to the
  provider, in place of OpenTelemetry's global one. The scheduled jobs run as before.
  ([08b500e](https://github.com/snykk/go-rest-boilerplate/commit/08b500e458cf68a7373ce685894b6cdc5a8e1f6b),
  [bb9bd66](https://github.com/snykk/go-rest-boilerplate/commit/bb9bd66d5a2da29a12e21668e4c4a5a3f03e0912),
  [f568d56](https://github.com/snykk/go-rest-boilerplate/commit/f568d56551f0de355cd0c337883df07ace9a572c))

### Fixed

- **The extension guide says what holds on this line too**: `docs/extending.md` said that no module has a
  scheduled job or sends mail yet, which is true of the core and not of the store. It now says so of the core.
  ([4704917](https://github.com/snykk/go-rest-boilerplate/commit/4704917e171080969877ff4f54175b1d1eb150ae))

## [advanced-ecommerce/v0.7.0] - 2027-01-02

The fifth release of the advanced example builds it on master v0.7.0: the headers that a store's page on another
origin needs are now added to the core's CORS policy, in place of a copy of it. The store answers as before, and
an upgrade has nothing to run or to change. The README also says when a monolith needs no inbox.

### Changed

- **Built on master v0.7.0**: the line merges master's v0.7.0, whose changes [CHANGELOG.md](CHANGELOG.md)
  lists: options that add headers to the CORS policy, and an Examples section that shows both lines as they
  are now.
  ([90aba6e](https://github.com/snykk/go-rest-boilerplate/commit/90aba6e6f910b9925eb9844220bb0c27afb26610))
- **The store's CORS headers, added to the core's policy**: `internal/app/handler.go` gives `httpserver.CORS`
  the headers that a page on another origin needs to check out and pay, and the line's copy of the whole
  policy is gone. Such a page may send and read what it could before.
  ([a949c19](https://github.com/snykk/go-rest-boilerplate/commit/a949c1971862ec4045bbc3908b708f84a48b7196))
- **The inbox is named as a choice of this example**: the README says why the line has one, beside Redis
  Streams and the outbox, and when a monolith needs none.
  ([37f065c](https://github.com/snykk/go-rest-boilerplate/commit/37f065ca54baaa3e9febf8f3f9927fe307b02616))

## [advanced-ecommerce/v0.6.3] - 2027-01-01

The fourth release of the advanced example, still on master v0.6.1, brings the work after the payment. Staff ship
and deliver orders and read what the store sold each day. A paid order can be cancelled until it is shipped, and
its money, its stock and its voucher go back. Buyers review what they received, and a customer who waits for a
product gets an email when it is back in stock. Five migrations run on an upgrade, and the old replicas of a
running store are stopped before the new ones start.

### Added

- **Shipping and delivery**: staff ship a paid order with a tracking, `POST /v1/orders/{id}/ship`, and record
  its delivery, `POST /v1/orders/{id}/deliver`. Its customer is emailed each time, and the order shows its
  `tracking`. `GET /v1/orders` takes a `state`, so `?state=paid` is what staff have to ship.
  ([69d30f6](https://github.com/snykk/go-rest-boilerplate/commit/69d30f626f2aeff9c406f4e8fe571d339c45fbbc),
  [3da1f8b](https://github.com/snykk/go-rest-boilerplate/commit/3da1f8bb8035ecc5fd62a15060343d519fb2ff45))
- **Cancelling a paid order**: `POST /v1/orders/{id}/cancel` also cancels an order that is paid and not shipped
  yet. It is `refund_pending` until its money went back, and then `refunded`: its stock is on sale again, its
  voucher can be used again, and its customer is emailed. While the provider makes no refunds,
  `GET /v1/orders?state=refund_pending` shows staff what is still owed. **When you upgrade a running store, stop
  its old replicas before you start the new ones**: an old one takes the new event `order.refunded` for one it
  need not handle, and the stock and the voucher of that order would not be given back.
  ([96f36e8](https://github.com/snykk/go-rest-boilerplate/commit/96f36e8c6220ff4b07a9f87c68d0c7c1fd0bd862),
  [7e30fb1](https://github.com/snykk/go-rest-boilerplate/commit/7e30fb1f84becc6de67bb1d669b6892bf33850fb),
  [7318b60](https://github.com/snykk/go-rest-boilerplate/commit/7318b603cdb5369f0f561a65cf7e933091880faf))
- **Sales report**: `GET /v1/reports/sales?from=&to=` shows staff the orders, the revenue, the refunds and the net
  of each day in UTC, and their totals, for 30 days up to today unless they ask for others. The new module
  `report` keeps it from the events `order.paid` and `order.refunded`. In a store that is upgraded it starts
  with the sales that `events.order` still holds, about the last `STREAM_MAX_LEN` events; there is no import of
  older ones.
  ([018ed8d](https://github.com/snykk/go-rest-boilerplate/commit/018ed8dfef33780ec0a7627e3704ecd460a8c9ed))
- **Product reviews**: a customer who received a product reviews it once, with a rating of 1 to 5 and a text,
  `POST /v1/products/{id}/reviews`, and anyone reads the reviews, `GET /v1/products/{id}/reviews`, with the
  author's name and never the account's ID. The email about a delivery invites to it. The new module `review`
  asks `order` whether the product was delivered, and is set with `REVIEW_DEFAULT_PAGE_SIZE` and
  `REVIEW_MAX_PAGE_SIZE`.
  ([3aee021](https://github.com/snykk/go-rest-boilerplate/commit/3aee021ab547748d5ac1b9545540960c2b5fe8d9))
- **Back in stock**: a customer asks for an email when a product is back in stock,
  `POST /v1/products/{id}/stock-alert`, or no longer, `DELETE` on the same path. `inventory` now publishes
  `stock.available` on the new stream `events.inventory` whenever a product goes from no available unit to some:
  a count, a cancelled, expired or refunded order, or a checkout that failed. The new job
  `notification.stock-alerts` then sends each customer one email, 100 a minute at most, and tries one that
  fails again every 5 minutes for 24 hours.
  ([61ea276](https://github.com/snykk/go-rest-boilerplate/commit/61ea2765be667a70df10cb0c99e2e5cdf140f468),
  [99195f3](https://github.com/snykk/go-rest-boilerplate/commit/99195f3f2121a3135142b445f97bcacc16385f76))
- **Operations in the README**: how a cancelled paid order gives everything back, and three flows to try: an
  order shipped, delivered and reviewed, a paid order cancelled, and a product that is back in stock.
  ([88030cb](https://github.com/snykk/go-rest-boilerplate/commit/88030cbf11416f9fb5ed7ebbb28373517908a89d))

### Fixed

- **Emails about orders that came more than once**: an email is recorded as sent also when the mail server took
  so long that the time of its event, `STREAM_HANDLER_TIMEOUT`, is over. Before, the event was handled again and
  its customer got the same email up to five times.
  ([8de1e9c](https://github.com/snykk/go-rest-boilerplate/commit/8de1e9c5aab88478008f6670537f3d11849b576f))

## [advanced-ecommerce/v0.6.2] - 2027-01-01

The third release of the advanced example, still on master v0.6.1, takes care of the payments that go wrong. One
whose webhook never comes is settled by asking the provider, and one that succeeds after its order was
cancelled is given back, also when the provider is down at that moment. Carts that nobody touched for a month
are removed, and a browser on another origin can check out and pay. Shipping and cancelling a paid order are for
a later release of the line.

### Added

- **Payment reconciliation**: a payment whose webhook never comes is settled all the same. The job
  `payment.reconcile` asks the provider every minute about the payments still waiting
  `PAYMENT_RECONCILE_AFTER` (2 minutes) after they started, and settles those that were paid or failed as the
  webhook would, once even when both come together. A payment its buyer abandoned is asked about ever more
  rarely, so old ones never crowd out new ones.
  ([7b58882](https://github.com/snykk/go-rest-boilerplate/commit/7b588822ae9e3973caa998e81de963eb9abdce3e))
- **Refunds of late payments**: a payment that succeeds after its order was cancelled is given back at the
  provider, once however often its events come. `GET /v1/orders/{id}/payment` shows the `refund`, and the
  order's history says `payment refunded`. While the provider is down the refund is tried again; after the last
  delivery it is `failed` and announced as `payment.refund_failed`, and `make replay-dead` makes it once the
  provider is back. For this, `internal/platform/stream` can call a hook before an event becomes a dead letter.
  A late payment that an earlier release recorded is not refunded by the upgrade.
  ([e73c5b8](https://github.com/snykk/go-rest-boilerplate/commit/e73c5b89074d4cee60c693ebb31381d116664de5),
  [8679123](https://github.com/snykk/go-rest-boilerplate/commit/86791231146a510bc807debab6ee658444f8fbe8),
  [a94ae0f](https://github.com/snykk/go-rest-boilerplate/commit/a94ae0f10c2b36f37798d40cb8181ea68ce0d3a4))
- **Cart cleanup**: the job `cart.cleanup` removes every hour the carts nobody changed for `CART_TTL` (30 days),
  a thousand at most each time, and never one that its customer is changing.
  ([aaab81d](https://github.com/snykk/go-rest-boilerplate/commit/aaab81d51c68b409c1ed169ac3d1d2ac6248d7d4))
- **The streams tool in the image**: `/app/streams` runs `replay-dead` beside the server, where Redis is in
  reach, such as with `docker compose exec api /app/streams replay-dead -stream <stream> -id <id>`.
  ([f066c68](https://github.com/snykk/go-rest-boilerplate/commit/f066c6883adc91268ba49dface8015f1dca003d9))
- **Failure paths in the README**: three flows to try: a webhook that never comes, a payment that comes after
  the cancellation, and a provider that is down when the money should go back.
  ([c20be69](https://github.com/snykk/go-rest-boilerplate/commit/c20be69e17da9d25d13615d7c6342700a6ffb70e))

### Fixed

- **Checkout from a browser on another origin**: a page on an origin of `HTTP_CORS_ALLOWED_ORIGINS` can now send
  `Idempotency-Key`, without which a checkout and a payment are refused, and read `Retry-After` and
  `Idempotency-Replayed`.
  ([81d9be3](https://github.com/snykk/go-rest-boilerplate/commit/81d9be30b0e6deffebb9c4e57713198c291b2c91))

## [advanced-ecommerce/v0.6.1] - 2026-12-29

The second release of the advanced example builds it on master v0.6.1: the weekly security scan now covers the
line, and a validation problem names a nested field by its path. The store itself does not change.

### Changed

- **Built on master v0.6.1**: the line merges master's v0.6.1, whose changes [CHANGELOG.md](CHANGELOG.md) lists. The
  weekly security scan now covers this line, a nested field of a refused body is named by its path, and the test
  commands of the README run in an interactive zsh. The upgrade of `golang.org/x/net` was already in
  `advanced-ecommerce/v0.6.0`.
  ([bb29b52](https://github.com/snykk/go-rest-boilerplate/commit/bb29b52a7774304031a43d0464d7e438fe675ab4))

## [advanced-ecommerce/v0.6.0] - 2026-12-29

The first release of the advanced example grows the core into the backend of an online store, on master
v0.6.0. A customer browses products, fills a cart, checks out with a voucher and pays at a provider that
answers by webhook; the stock, the voucher and the emails follow from events carried by an outbox and Redis
Streams, and an order nobody pays is cancelled by a job. Eight modules and ten platform packages come with
seed data, a fake payment provider and a CI job that buys a product. The store is a simulation that shows the
architecture under pressure, not a reference for real commerce. Refunds, the reconciliation of payments whose
webhook never comes, and shipping are for later releases of the line.

### Added

- **Platform packages for the line**: a Redis client that every Redis-backed package shares, traced and
  measured, with a readiness check, opened and closed with the database pool; an outbox that stores a
  module's events in the transaction of the change they announce, with a relay that publishes them, and an
  inbox that lets a consumer apply an event delivered twice only once; Redis Streams consumer groups that
  acknowledge an event once its handler succeeds and move one that keeps failing to a dead letter stream,
  which `cmd/streams` replays once its cause is fixed; leases in Postgres, and a cron runner that runs each
  job on the one replica holding its lease; rate limits shared by every replica, which let requests through
  while Redis is down; idempotency keys that answer a repeated `POST` with its first response, and refuse
  it with 503 while Redis is down rather than run it unprotected; a JSON cache over Redis, whose misses and
  failures a caller falls through; and an outgoing HTTP client with a timeout and a client span per
  attempt, retries with backoff for idempotent calls, and one log record per call without its query,
  headers or bodies.
  ([e895989](https://github.com/snykk/go-rest-boilerplate/commit/e895989e273b812d2f57326f36f5b9ecd1b8852c),
  [46c974f](https://github.com/snykk/go-rest-boilerplate/commit/46c974fdca6119980ab77ea6ce91d7dc7e923c86),
  [4aa8b4c](https://github.com/snykk/go-rest-boilerplate/commit/4aa8b4c92df01ce8ed75fbf794fcc079822ff9f8),
  [4c9a4be](https://github.com/snykk/go-rest-boilerplate/commit/4c9a4beb3aa8f069cd6ca9673fc8003405638683),
  [9739d17](https://github.com/snykk/go-rest-boilerplate/commit/9739d17b2487d9fcf2b7c8ce1eb9e48068898273),
  [d00e1e8](https://github.com/snykk/go-rest-boilerplate/commit/d00e1e862247a74b80a1cb6d70c085d7c10e75b2))
- **Accounts**: the standard example's `identity` module, copied as `account`, with registration, email
  verification, sign-in, rotating refresh tokens, and password resets and changes. Its roles are `customer`,
  which every registration gets, and `staff`, which only an operator grants. A customer keeps up to 10
  shipping addresses under `/v1/account/addresses`. Requests are limited per client address on every `/v1`
  route, and more tightly on the public account routes. The core's articles are the store's news pages, which
  only staff write.
  ([50401f2](https://github.com/snykk/go-rest-boilerplate/commit/50401f227aba70a292a9e769bb6ee3b2ce20b967),
  [4dd5b94](https://github.com/snykk/go-rest-boilerplate/commit/4dd5b944277f26dd27cabd9b73e9c66fc892a2c4),
  [8d226ef](https://github.com/snykk/go-rest-boilerplate/commit/8d226efc2be5c0e9925efac3a313c76756da2700))
- **A store's catalog, stock, vouchers and carts**: anyone browses products by category, price and name,
  in one currency that a setting names, with the busiest reads cached in Redis; staff manage the products,
  a tree of categories one level deep, the stock and the vouchers. Stock and vouchers are reserved for an
  order all or none, under row locks, so concurrent orders never take the same unit or pass a voucher's
  quota, and a job on one replica gives back what an order that was never placed still held. A voucher
  takes a percentage or a fixed amount off, within its dates, its minimum and its limit per account. A
  customer's cart holds up to 50 products and is priced from the catalog on every read.
  ([ea4e7ea](https://github.com/snykk/go-rest-boilerplate/commit/ea4e7eab4311fce52241910fd8ca062187d0aaf5),
  [6d6efd5](https://github.com/snykk/go-rest-boilerplate/commit/6d6efd520b39c25df8dd944f99a1d3919faa74bf),
  [f85dcdb](https://github.com/snykk/go-rest-boilerplate/commit/f85dcdb96e081f9c4433146c90ada461d3e68357),
  [43349ff](https://github.com/snykk/go-rest-boilerplate/commit/43349ff0cde7d18c899a2046db39360ae9b34904))
- **Checkout**: a customer previews what the cart costs with a voucher, then checks it out into an order
  at the prices of now, to one of their addresses. A checkout reserves the stock and holds the voucher
  first and gives both back when it fails; it carries an `Idempotency-Key`, so a repeat gets the first
  answer instead of a second order, and is limited per customer. An order is cancelled by its customer, by
  staff, or on its own when it is not paid within `ORDER_PAYMENT_WINDOW`. Each placed or cancelled order
  is announced by an event written in the order's own transaction and carried over Redis Streams, from
  which the stock and the vouchers are kept or given back, and the ordered units leave the cart, once
  each.
  ([bd79428](https://github.com/snykk/go-rest-boilerplate/commit/bd794280190ae9165c49a6c09be3b4fad108732a),
  [83bfe27](https://github.com/snykk/go-rest-boilerplate/commit/83bfe27a3e2bee39527bd76c85be9696e5333e3b))
- **Payment**: a customer pays an order at a payment provider, a fake one that `cmd/fakepay` runs in
  development, whose tokens decide how a payment ends. The provider tells the store by webhook, which counts
  only with its signature of the last minutes, and once however often it comes. An order has one payment at a
  time, and a declined one can be followed by another. A payment that succeeds makes the order paid, sells
  its stock and uses up its voucher, also when it comes after the order's time but before the order is
  cancelled; one that comes after the cancel is recorded on the order for staff. The customer gets an email
  when an order is paid or cancelled, which is tried again when the mail server does not take it.
  ([562ff95](https://github.com/snykk/go-rest-boilerplate/commit/562ff95ba0b87a932807a043b84e81c76d31c023),
  [8acb7a1](https://github.com/snykk/go-rest-boilerplate/commit/8acb7a16e1bd07e918e856d091144b8e03094fb1),
  [9b0a3c0](https://github.com/snykk/go-rest-boilerplate/commit/9b0a3c0891759fbd14da8ff00b082b6ad618dd21),
  [763e7b3](https://github.com/snykk/go-rest-boilerplate/commit/763e7b3e189fbaf8873059b02f6a2a4d038486d2))
- **Seed data and a smoke test**: `make seed`, or the compose profile `seed`, fills a development database
  with a member of staff, a customer with an address, products with their stock and two vouchers, and refuses
  to run in production. CI starts the compose stack, seeds it, and buys a product from the cart to the
  confirmation email. The README says what the line adds to `master`, how a purchase travels, and which
  commands try it.
  ([93baa83](https://github.com/snykk/go-rest-boilerplate/commit/93baa8327093bfc9a59648938e9f4f39830ab8e3),
  [e50ebce](https://github.com/snykk/go-rest-boilerplate/commit/e50ebceff533bc87274cf7454415f90d8127e3a5),
  [5d6f641](https://github.com/snykk/go-rest-boilerplate/commit/5d6f641fb071d6ccb4f4dfa1e190bd8503ea375e))

### Fixed

- **A vulnerable dependency**: `golang.org/x/net` moves from v0.62.0, which master v0.6.0 still has, to
  v0.64.0, past [GO-2026-7052](https://pkg.go.dev/vuln/GO-2026-7052), an excessive use of CPU in
  `ReverseProxy`. `golang.org/x/crypto` follows to v0.60.0.
  ([3a1d14a](https://github.com/snykk/go-rest-boilerplate/commit/3a1d14a37ec97109899acc43914f7ec0e44e2872))

[advanced-ecommerce/v0.8.0]: https://github.com/snykk/go-rest-boilerplate/compare/advanced-ecommerce/v0.7.0...advanced-ecommerce/v0.8.0
[advanced-ecommerce/v0.7.0]: https://github.com/snykk/go-rest-boilerplate/compare/advanced-ecommerce/v0.6.3...advanced-ecommerce/v0.7.0
[advanced-ecommerce/v0.6.3]: https://github.com/snykk/go-rest-boilerplate/compare/advanced-ecommerce/v0.6.2...advanced-ecommerce/v0.6.3
[advanced-ecommerce/v0.6.2]: https://github.com/snykk/go-rest-boilerplate/compare/advanced-ecommerce/v0.6.1...advanced-ecommerce/v0.6.2
[advanced-ecommerce/v0.6.1]: https://github.com/snykk/go-rest-boilerplate/compare/advanced-ecommerce/v0.6.0...advanced-ecommerce/v0.6.1
[advanced-ecommerce/v0.6.0]: https://github.com/snykk/go-rest-boilerplate/compare/v0.6.0...advanced-ecommerce/v0.6.0
