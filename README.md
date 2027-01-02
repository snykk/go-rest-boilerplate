# go-rest-boilerplate

A minimal, REST-first starting point for HTTP APIs in Go. Feature modules live under `internal/modules`,
each with Clean Architecture layers inside: a domain, use cases that own their ports, a REST transport and a
Postgres gateway. They are served by `net/http` over shared platform packages. The core ships with one
reference module, `article`, and the seams most services need: units of work, settings per module,
authentication and in-process events. [docs/extending.md](docs/extending.md) shows where everything else plugs
in, such as background jobs, an outbox, caching and rate limits.

This branch, `examples/advanced-ecommerce`, is an example built on that core, the backend of an online store:
[Examples: advanced-ecommerce](#examples-advanced-ecommerce) says what it adds to the core and how to try it.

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
docker compose -f deployment/compose.yml --profile seed run --build --rm seed
curl 'localhost:8080/v1/products?sort=price&limit=3'
docker compose -f deployment/compose.yml down -v
```

The stack starts Postgres, Redis, Mailpit and a fake payment provider, applies the migrations once, then
serves the API on `:8080`. The seed fills the store with products; it can run again without adding anything
twice, and it refuses `APP_ENV=production`. [Flows to try](#flows-to-try) buys something. The Swagger UI is at
<http://localhost:8080/swagger/index.html>, and the emails the API sends are at <http://localhost:8025>.

## Local development

Requires Go 1.26 or newer, a PostgreSQL server and a Redis server.

```sh
cp .env.example .env
make migrate-up
make seed
make run
```

Point `DATABASE_URL` and `REDIS_URL` in `.env` at your servers first. `make seed` is optional and for
development only: it creates two accounts, products with their stock, and vouchers. To pay an order, run the
fake payment provider with `make run-fakepay` in a terminal of its own. The emails go to `MAIL_SMTP_ADDR`;
`docker compose -f deployment/compose.yml up -d mailpit` runs a mail server there that keeps every message.

`make help` lists every target. [AGENTS.md](AGENTS.md) holds the rules for changing the code: architecture,
conventions, and the definition of done.

## Examples: advanced-ecommerce

`examples/advanced-ecommerce` shows what a single service looks like when the business puts pressure on it:
many modules in one database, a checkout that several of them take part in, events that must not be lost,
background work shared by replicas, and an outside provider that calls back when it likes. It is a backend
only, a REST API.

> This e-commerce domain is a simulation built to show the architecture under realistic pressure: modules
> that call each other, events that must not be lost, background work, and failure paths. It is not a
> reference for a real store. Real commerce adds taxes, shipping rates and carriers, multiple currencies,
> fraud checks, PCI-compliant payment handling, returns logistics, and much more; none of that is modeled
> here, and the payment provider is a fake.

**The infrastructure is an example too.** Pick the simplest design that keeps your events from being lost;
these three are choices made here for what they teach, not what every monolith needs:

- **Redis Streams** carries the events between modules because it shows a broker behind adapters, one that
  could be swapped when modules become services. In a real monolith, each module reading an outbox straight
  from Postgres, or another simpler approach, is often enough.
- **The outbox** is needed here because the events leave Postgres for Redis and because a unit of work never
  spans two modules: the reaction to a change is a second write, which a crash between the two would lose (the
  dual-write problem). A simpler monolith that lets one transaction span its modules, with no broker, needs no
  outbox for reactions inside the database. An effect outside it, such as an email or a call to a payment
  provider, still needs a durable record first: an outbox, or a plain table of jobs.
- **The inbox** is needed here because the relay and the stream can deliver an event twice. Where a reaction
  runs in the same transaction as its change, or doing it twice changes nothing, no inbox is needed.

### What it adds to `master`

**Modules.** Each has a card, its README, with its endpoints, rules, events and reading order. A module calls
another only through that module's `api.go` and `contract/`, never in a cycle, and reacts to the events of
others.

| Module | What it does | Calls | Reacts to |
|---|---|---|---|
| [`account`](internal/modules/account/README.md) | Registration, sign-in, roles and shipping addresses: the standard example's `identity`, copied | | |
| [`catalog`](internal/modules/catalog/README.md) | Products and categories, with the busiest reads cached in Redis | | |
| [`inventory`](internal/modules/inventory/README.md) | Stock, reserved for an order all or none and given back by a refund; it says when a product is available again | `catalog` | orders |
| [`voucher`](internal/modules/voucher/README.md) | Vouchers with a quota and a limit per account, whose use a refund gives back | | orders |
| [`cart`](internal/modules/cart/README.md) | One cart per customer, priced from the catalog on every read | `catalog` | orders |
| [`order`](internal/modules/order/README.md) | The preview, the checkout, and an order until it is delivered, cancelled or refunded | `account`, `cart`, `catalog`, `inventory`, `voucher` | payments |
| [`payment`](internal/modules/payment/README.md) | Payments at the provider, settled by its signed webhook or by asking it, and refunds | `order` | orders |
| [`report`](internal/modules/report/README.md) | The sales and refunds of each day, for staff, kept up to date from events alone | | orders |
| [`review`](internal/modules/review/README.md) | What customers say about the products they received | `account`, `catalog`, `order` | |
| [`notification`](internal/modules/notification/README.md) | The emails about orders, and about products that are back in stock to those who asked | `account`, `catalog` | orders, stock |

The core's `article` stays as the store's news pages: anyone reads them, only staff write them.

**Platform packages** that this line adds to `internal/platform/`:

| Package | What it does |
|---|---|
| `redis` | One client for every package below, traced and measured, with a readiness check |
| `outbox`, `inbox` | Events written in the transaction of the change they announce and published by a relay; an event delivered twice applied once |
| `stream` | Redis Streams consumer groups: an event is acknowledged once its handler succeeds, and one that keeps failing goes to a dead letter stream, from which `make replay-dead` brings it back |
| `ratelimit` | Limits per client address and per account, shared by the replicas; requests pass while Redis is down |
| `idempotency` | The first answer replayed to a request sent again with its `Idempotency-Key`; 503 while Redis is down, rather than running it unprotected |
| `cache` | JSON kept in Redis for a while; a failure counts as a miss |

The line also wires three packages that the core has and leaves unwired: `cron` and `lease` for the scheduled
jobs of six modules, each run on the one replica that holds its lease in the table `leases`, and `httpclient`
for the calls of `payment` to its provider.

**Binaries:** `cmd/fakepay`, the payment provider's stand-in; `cmd/streams`, which replays dead letters; and
`cmd/seed`, the development data.

### How a purchase travels

```
POST /v1/checkout               order      reserves the stock and holds the voucher, then writes the order
                                           and order.placed in one transaction
   └─ events.order ──────────► inventory, voucher   keep what they hold until the order is paid or cancelled
                                cart       takes the ordered units out
POST /v1/orders/{id}/payment    payment    asks order what it costs and opens a payment at the provider
   the buyer confirms at the provider, which calls back when it is done
POST /v1/payments/webhook       payment    checks the signature, settles the payment, writes payment.succeeded
   └─ events.payment ────────► order      becomes paid, writes order.paid
        └─ events.order ─────► inventory  sells the units   voucher  uses up the voucher
                                report     counts the sale       notification   emails the customer
```

A paid order that is cancelled gives its money back first, and then everything else:

```
POST /v1/orders/{id}/cancel     order      becomes refund_pending, writes order.refund_requested
   └─ events.order ──────────► payment    refunds it at the provider, writes payment.refund_succeeded
        └─ events.payment ───► order      becomes refunded, writes order.refunded
             └─ events.order ► inventory  puts the units back, writes stock.available if none was left
                               voucher    gives the use back
                               report     counts the refund
                               notification   emails the customer
                  └─ events.inventory ► notification   emails, from a job, those who wait for the product
```

A payment that succeeds after its order was cancelled goes back the same way it came:

```
   events.payment ────────────► order      stays cancelled, records the payment, writes order.refund_requested
        └─ events.order ─────► payment    refunds it at the provider, writes payment.refund_succeeded
             └─ events.payment ► order     notes the refund in its history
```

No transaction spans two modules, and no request waits for a reaction. Whatever dies on the way is picked up
again: an event stays in the outbox until it is published and in the stream until it is handled, a checkout
that died gives back what it held once its time is over, an order nobody pays is cancelled by a job, and a
payment whose webhook never comes is settled by asking the provider.

### Run it

```sh
make docker-up
docker compose -f deployment/compose.yml --profile seed run --build --rm seed
```

The first command starts Postgres, Redis, Mailpit, the fake payment provider on `:8090` and, once the
migrations are applied, the API on `:8080`. The second is the seed data; `--rm` leaves no stopped container
behind for `make docker-down` to miss. It creates `staff@example.com` with the password `staff-password`,
`customer@example.com` with `customer-password` and an address, three categories, twelve products with their
stock, one of them sold out, and the vouchers `WELCOME10` (10% off) and `LAST3` (USD 5.00 off, for three
orders only). The emails are at <http://localhost:8025>. `make docker-down` stops the stack and deletes its
volumes.

### Flows to try

The commands need `jq`. They run in one shell, from top to bottom.

```sh
api=localhost:8080/v1
json='Content-Type: application/json'
login() {
  curl -s -X POST $api/auth/login -H "$json" -d "{\"email\":\"$1\",\"password\":\"$2\"}" | jq -r .access_token
}
product() { curl -s "$api/products?q=$1" | jq -r '.items[0].id'; }
customer="Authorization: Bearer $(login customer@example.com customer-password)"
staff="Authorization: Bearer $(login staff@example.com staff-password)"
put() { curl -s -X PUT $api/cart/items/$(product $1) -H "$customer" -H "$json" -d "{\"quantity\":$2}"; }
checkout() {
  curl -s -X POST $api/checkout -H "$customer" -H "$json" -H "Idempotency-Key: $1" \
    -d "{\"address_id\":\"$address\",\"voucher_code\":\"$2\"}"
}
pay() {
  curl -s -X POST $api/orders/$order/payment -H "$customer" -H "Idempotency-Key: $(uuidgen)" |
    jq -r .confirm_url
}
```

**A customer fills a cart, sees what it costs, and checks out.** The preview holds nothing; the checkout
leaves two mugs fewer available. The second checkout repeats the key and answers the same order, not another
one; the third uses the key for another request and is refused with `idempotency_key_reused`.

```sh
curl -s "$api/products?q=mug&sort=price" | jq -c '.items[] | [.name, .price]'
put stoneware 2 | jq
curl -s -X POST $api/checkout/preview -H "$customer" -H "$json" -d '{"voucher_code":"WELCOME10"}' | jq
address=$(curl -s $api/account/addresses -H "$customer" | jq -r '.items[0].id')
key=$(uuidgen)
order=$(checkout $key WELCOME10 | jq -r .id); echo $order
checkout $key WELCOME10 | jq -r .id
checkout $key LAST3 | jq -r .code
curl -s $api/products/$(product stoneware)/stock | jq
```

A customer can use `WELCOME10` once: to run this again, use another voucher or none (`""`).

**The first payment is declined, the second succeeds.** The buyer confirms at the provider with a test token:
`tok_success`, `tok_declined`, `tok_delayed` (the webhook comes a minute later) or `tok_silent` (none comes).
The pause gives the events the time to travel.

```sh
curl -s -X POST "$(pay)" -H "$json" -d '{"token":"tok_declined"}' | jq -r .status
curl -s -X POST "$(pay)" -H "$json" -d '{"token":"tok_success"}' | jq -r .status
sleep 5
curl -s $api/orders/$order -H "$customer" | jq '{state, history}'
curl -s $api/orders/$order/payment -H "$customer" | jq -c '.items[] | [.state, .failure_reason]'
curl -s $api/vouchers -H "$staff" | jq -c '.items[] | [.code, .held, .redeemed]'
```

The confirmation is in Mailpit's inbox.

**Staff ship the order, and the customer reviews what arrived.** `state=paid` is what staff have to ship. The
first review is refused with `review_not_allowed`, since nothing was delivered yet. Each step sends an email.

```sh
review() {
  curl -s -X POST $api/products/$(product stoneware)/reviews -H "$customer" -H "$json" \
    -d '{"rating":5,"body":"Keeps the tea warm."}'
}
curl -s "$api/orders?state=paid" -H "$staff" | jq -c '.items[] | [.id, .state, .total]'
curl -s -X POST $api/orders/$order/ship -H "$staff" -H "$json" -d '{"tracking":"JNE 0042"}' |
  jq -c '[.state, .tracking]'
review | jq -r .code
curl -s -X POST $api/orders/$order/deliver -H "$staff" | jq -r .state
review | jq -c '[.author, .rating]'
curl -s $api/products/$(product stoneware)/reviews | jq -c '.items[] | [.author, .rating, .body]'
```

**What cannot be bought is refused, and a cancelled order gives everything back.** The first checkout answers
`out_of_stock`. The second reserves the last fountain pen, and its cancellation makes it available again.

```sh
put pour-over 1 | jq .subtotal
checkout $(uuidgen) "" | jq '{code, detail}'
curl -s -X DELETE $api/cart -H "$customer"
put fountain 1 | jq .subtotal
last=$(checkout $(uuidgen) LAST3 | jq -r .id)
curl -s $api/products/$(product fountain)/stock | jq -c
curl -s -X POST $api/orders/$last/cancel -H "$customer" | jq -r .state
sleep 3
curl -s $api/products/$(product fountain)/stock | jq -c
```

An order nobody pays is cancelled the same way after `ORDER_PAYMENT_WINDOW`: start the stack with
`ORDER_PAYMENT_WINDOW=1m make docker-up`, check out, and look at the order two minutes later.

**A paid order is cancelled, and everything goes back.** It is `refund_pending` until the provider has made the
refund, then `refunded`. `look` shows the stock of the mug, what was used of each voucher, and the orders, the
revenue, the refunds and the net of the sales report: with the order paid, and after its refund.

```sh
look() {
  curl -s $api/products/$(product stoneware)/stock | jq -c .available
  curl -s $api/vouchers -H "$staff" | jq -c '.items[] | [.code, .held, .redeemed]'
  curl -s $api/reports/sales -H "$staff" | jq -c '.totals[] | [.orders, .revenue, .refunds, .net]'
}
put stoneware 1 | jq .subtotal
order=$(checkout $(uuidgen) LAST3 | jq -r .id)
curl -s -X POST "$(pay)" -H "$json" -d '{"token":"tok_success"}' | jq -r .status
sleep 5
look
curl -s -X POST $api/orders/$order/cancel -H "$customer" | jq -r .state
sleep 5
curl -s $api/orders/$order -H "$customer" | jq '{state, history}'
look
```

**A product is back in stock, and who asked for it hears of it.** The pour-over set is sold out. The customer
asks for an email, staff count three sets, and the job `notification.stock-alerts`, which runs every minute,
sends it. The last command asks Mailpit for its newest message.

```sh
pourover=$api/products/$(product pour-over)
curl -s -o /dev/null -w '%{http_code}\n' -X POST $pourover/stock-alert -H "$customer"
curl -s -X PUT $pourover/stock -H "$staff" -H "$json" -d '{"on_hand":3}' | jq -c
sleep 70
curl -s 'localhost:8025/api/v1/messages?limit=1' | jq -r '.messages[] | .Subject, .Snippet'
```

**The webhook never comes, and the order is paid all the same.** The provider takes the money for
`tok_silent` but does not say so. Two minutes after the payment started (`PAYMENT_RECONCILE_AFTER`) the job
`payment.reconcile`, which runs every minute, asks.

```sh
put stoneware 1 | jq .subtotal
order=$(checkout $(uuidgen) "" | jq -r .id)
curl -s -X POST "$(pay)" -H "$json" -d '{"token":"tok_silent"}' | jq -r .status
curl -s $api/orders/$order -H "$customer" | jq -r .state
sleep 190
curl -s $api/orders/$order -H "$customer" | jq '{state, history}'
```

**The payment comes after the cancellation, and goes back.** The webhook of `tok_delayed` takes a minute, in
which the customer cancels. The order stays cancelled, and its payment is refunded.

```sh
put stoneware 1 | jq .subtotal
order=$(checkout $(uuidgen) "" | jq -r .id)
curl -s -X POST "$(pay)" -H "$json" -d '{"token":"tok_delayed"}' | jq -r .status
curl -s -X POST $api/orders/$order/cancel -H "$customer" | jq -r .state
sleep 70
curl -s $api/orders/$order -H "$customer" | jq '{state, history}'
curl -s $api/orders/$order/payment -H "$customer" | jq -c '.items[] | [.state, .refund.state, .refund.amount]'
```

**The provider is down when the money should go back.** Here the webhook is sent by hand, signed with the
development secret, once the provider is paused. The refund is tried five times in about two minutes, then it is
`failed` and its event is a dead letter. With the provider back, the operator's tool puts the event on its
stream again, and the refund succeeds.

```sh
compose() { docker compose -f deployment/compose.yml "$@"; }
put stoneware 1 | jq .subtotal
order=$(checkout $(uuidgen) "" | jq -r .id)
curl -s -X POST "$(pay)" -H "$json" -d '{"token":"tok_silent"}' | jq -r .status
curl -s -X POST $api/orders/$order/cancel -H "$customer" | jq -r .state
intent=$(curl -s $api/orders/$order/payment -H "$customer" | jq -r '.items[0].intent_id')
compose pause fakepay
body="{\"id\":\"evt_$(uuidgen)\",\"type\":\"payment_intent.succeeded\",\"intent\":{\"id\":\"$intent\"}}"
now=$(date +%s)
signature=$(printf '%s.%s' "$now" "$body" | openssl dgst -sha256 -hmac development-payment-webhook-secret)
curl -s -o /dev/null -w '%{http_code}\n' -X POST $api/payments/webhook -H "$json" \
  -H "Fakepay-Signature: t=$now,v1=${signature##* }" -d "$body"
sleep 180
curl -s $api/orders/$order/payment -H "$staff" | jq -c '.items[] | [.state, .refund.state]'
compose unpause fakepay
dead=$(compose exec -T redis redis-cli --raw XREVRANGE events.order.dead + - COUNT 1 | head -n 1)
compose exec -T api /app/streams replay-dead -stream events.order -id "$dead"
sleep 5
curl -s $api/orders/$order/payment -H "$staff" | jq -c '.items[] | [.state, .refund.state]'
```

Against a Redis that the host reaches, `make replay-dead stream=events.order id=<id>` does the same.

**The events, as they are on the streams:**

```sh
docker compose -f deployment/compose.yml exec redis redis-cli XREVRANGE events.order + - COUNT 1
docker compose -f deployment/compose.yml exec redis redis-cli XINFO GROUPS events.order
```

`events.payment` and `events.inventory` are the other two.

**From a request to its reactions in one trace.** An event carries the trace of the request that caused it, so
a checkout and every consumer of its event are one trace, and so are the provider's webhook, the order it
pays, and the stock, the voucher and the email that follow. Start the stack with the [collector and
Jaeger](#observability), buy something, and look for `POST /v1/checkout` and `POST /v1/payments/webhook` at
<http://localhost:16686>.

### Learning path

One commit per step, each of them building and passing its tests. `git log --reverse --oneline --no-merges
origin/master..HEAD` lists them in this order, among commits that record changes in
`CHANGELOG.advanced-ecommerce.md` or prepare a release.

| Step | Commit | What to read |
|---|---|---|
| 1 | `feat(redis): add a shared Redis client and start it with the app` | `internal/platform/redis` and `internal/app/app.go`: one more resource opened, checked and closed |
| 2 | `feat(outbox): store events with their change and apply them once` | `internal/platform/outbox` and `inbox`: the two halves of at-least-once delivery |
| 3 | `feat(stream): carry events over Redis Streams with dead letters` | `internal/platform/stream/consumer.go`: when an event is acknowledged, claimed or given up; `cmd/streams` |
| 4 | `feat(cron): run each job on the replica that holds its lease` | `internal/platform/lease`, then `cron`; both are in the core since `v0.8.0` |
| 5 | `feat(idempotency): limit requests and replay repeated ones` | `internal/platform/ratelimit` and `idempotency`: what each does while Redis is down |
| 6 | `feat(httpclient): add a JSON cache and an outgoing HTTP client` | `internal/platform/cache` and `httpclient`, which is in the core since `v0.8.0` |
| 7 | `feat(account): add accounts, copied from the standard example's identity` | `internal/modules/account` |
| 8 | `feat(account): add shipping addresses` | `account/usecase` and `gateway/postgres`: a second aggregate in a module |
| 9 | `feat(article): keep the news pages' writes for staff` | `internal/app/routes.go`: a role on a module that knows none |
| 10 | `feat(catalog): add products and categories with cached reads` | `catalog/gateway/cache`: a cache in front of a repository |
| 11 | `feat(inventory): reserve stock for orders` | `inventory/gateway/postgres`: row locks in one order, so nothing is sold twice or deadlocks |
| 12 | `feat(voucher): hold vouchers against their quota` | `voucher/domain`: a scarce thing held, then used or given back |
| 13 | `feat(cart): add a cart priced from the catalog` | `cart/gateway/catalog`: another module behind a port |
| 14 | `feat(order): check out a cart into an order that expires` | `order/usecase/checkout.go`: steps across modules without a shared transaction, and what undoes them |
| 15 | `feat: react to placed and cancelled orders` | the `transport/event/` of `inventory`, `voucher` and `cart` |
| 16 | `feat(fakepay): add a fake payment provider for development` | `internal/fakepay`: the other side of a webhook |
| 17 | `feat(payment): pay an order at the provider and settle it by webhook` | `payment/usecase` and `transport/rest`: a call that may fail halfway, and a caller proven by its signature |
| 18 | `feat: mark an order paid and commit its stock and voucher` | `order/usecase/mark_paid.go` and `internal/app/paid_orders_integration_test.go`: the whole purchase |
| 19 | `feat(notification): email order confirmations and cancellations` | `notification/usecase/notification.go`: an effect that cannot be rolled back |
| 20 | `feat(seed): add the store's development data` | `cmd/seed` |
| 21 | `ci: buy a product end to end on the example line` | the `smoke` job of `.github/workflows/ci.yml` |
| 22 | `feat(payment): settle payments whose webhook never comes` | `payment/usecase/reconcile_payments.go`: asking when nobody calls, ever more rarely |
| 23 | `feat(stream): tell a consumer's owner about its dead letters` | `internal/platform/stream/option.go`, then `giveUp` in `consumer.go`: the last thing to do before a dead letter |
| 24 | `feat(payment): give the money of a payment back at the provider` | `payment/usecase/refund_payment.go` and `fail_refund.go`: an effect outside the database, made once |
| 25 | `feat(order): give back a payment that comes after the cancellation` | `order/usecase/mark_paid.go` and `internal/app/refunds_integration_test.go`: compensation, and a provider that is down |
| 26 | `feat(cart): remove carts nobody touched for a month` | `cart/gateway/postgres/cart_remove_stale.go`: a cleanup that waits for nobody |
| 27 | `fix(app): let browsers on other origins send idempotency keys` | `internal/app/cors_integration_test.go`: what a store's page on another origin has to send and read |
| 28 | `build: put the streams tool in the image` | `deployment/Dockerfile`: an operator's tool where the operator is |
| 29 | `feat(order): ship and deliver paid orders` | `order/domain/order.go` and `order/usecase/ship_order.go`: states that only move forward, and who may move them |
| 30 | `feat(notification): email shipped and delivered orders` | `notification/transport/event/order_shipped.go`: one more reaction, with nothing changed where the event comes from |
| 31 | `feat: give back the stock and the voucher of a refunded order` | `inventory/usecase/restock.go` and `voucher/usecase/return.go`: an event that comes before the one it follows from |
| 32 | `feat(notification): email refunded orders` | `notification/usecase/send_order_refund.go` |
| 33 | `feat(order): refund a paid order that is cancelled` | `order/usecase/cancel_order.go` and `internal/app/order_refunds_integration_test.go`: a compensation across four modules, started by a request |
| 34 | `feat(report): count sales and refunds by day` | `internal/modules/report`: a read model that asks no other module |
| 35 | `feat(review): let buyers review what they received` | `review/usecase/create_review.go`: a rule whose answer another module has, and why it is not part of `catalog` |
| 36 | `fix(notification): record a sent email even after its deadline` | `recording` in `notification/usecase/notification.go`: what must still happen after an effect that cannot be taken back |
| 37 | `feat(inventory): announce products that are available again` | `inventory/usecase/announce.go` and `gateway/postgres/stock_set_on_hand.go`: a change told from what the locked row held before |
| 38 | `feat(notification): email customers when a product is back in stock` | `notification/usecase/send_stock_alerts.go`: many effects of one event, each tried on its own |
| 39 | `refactor(app): add the store's headers to the core's CORS policy` | `internal/app/handler.go`: the core's policy with three headers more, in place of the copy that step 27 made |

### Releases of this example

| Release | Built on | What it brings |
|---|---|---|
| [`advanced-ecommerce/v0.6.0`](https://github.com/snykk/go-rest-boilerplate/tree/advanced-ecommerce/v0.6.0) | [`v0.6.0`](https://github.com/snykk/go-rest-boilerplate/tree/v0.6.0) | The store from the catalog to a paid order: eight modules, the platform packages for events, scheduled jobs, limits and idempotency under them, a fake payment provider, seed data and a smoke test |
| [`advanced-ecommerce/v0.6.1`](https://github.com/snykk/go-rest-boilerplate/tree/advanced-ecommerce/v0.6.1) | [`v0.6.1`](https://github.com/snykk/go-rest-boilerplate/tree/v0.6.1) | Master's security scans release on the line: a weekly vulnerability scan, and invalid fields named by their path |
| [`advanced-ecommerce/v0.6.2`](https://github.com/snykk/go-rest-boilerplate/tree/advanced-ecommerce/v0.6.2) | [`v0.6.1`](https://github.com/snykk/go-rest-boilerplate/tree/v0.6.1) | The failure paths of a payment: one whose webhook never comes is settled all the same, and one that comes after its order was cancelled is refunded; old carts are removed, and a browser on another origin can check out |
| [`advanced-ecommerce/v0.6.3`](https://github.com/snykk/go-rest-boilerplate/tree/advanced-ecommerce/v0.6.3) | [`v0.6.1`](https://github.com/snykk/go-rest-boilerplate/tree/v0.6.1) | The operations of the store: staff ship and deliver orders and read a sales report, a paid order can be cancelled and is refunded, buyers review what they received, and customers hear when a product is back in stock |
| [`advanced-ecommerce/v0.7.0`](https://github.com/snykk/go-rest-boilerplate/tree/advanced-ecommerce/v0.7.0) | [`v0.7.0`](https://github.com/snykk/go-rest-boilerplate/tree/v0.7.0) | Master's CORS headers release on the line: the store adds its headers to the core's CORS policy and drops its own copy; when a monolith needs no inbox |
| [`advanced-ecommerce/v0.8.0`](https://github.com/snykk/go-rest-boilerplate/tree/advanced-ecommerce/v0.8.0) | [`v0.8.0`](https://github.com/snykk/go-rest-boilerplate/tree/v0.8.0) | Master's background jobs and HTTP client release on the line: the store runs its jobs and calls its provider with the core's packages, which came from here, and drops its own copies |

Each release is a tag `advanced-ecommerce/vX.Y.Z` on `examples/advanced-ecommerce`, built on a release of
`master`; [CHANGELOG.advanced-ecommerce.md](CHANGELOG.advanced-ecommerce.md) records what each one changed.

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
| `REDIS_URL` | required | The Redis server as a `redis://`, `rediss://` or `unix://` URL. It holds the streams and the idempotency keys, so let it persist them, as compose's append-only file does, and evict none |
| `REDIS_POOL_SIZE` | `10` | The most connections open at once; at most `10000` |
| `REDIS_DIAL_TIMEOUT` | `5s` | How long opening a connection may take |
| `REDIS_READ_TIMEOUT` | `3s` | How long the wait for a command's reply may take |
| `OUTBOX_POLL_INTERVAL` | `1s` | How often a relay looks for events to publish |
| `OUTBOX_BATCH_SIZE` | `100` | The most events it publishes at once |
| `OUTBOX_RETENTION` | `168h` | How long a published event stays in its outbox table |
| `STREAM_MAX_LEN` | `100000` | About how many events a stream keeps |
| `STREAM_CLAIM_IDLE` | `30s` | How long an event stays with a consumer that did not finish it before another takes it |
| `STREAM_MAX_DELIVERIES` | `5` | How often an event is tried before it goes to the dead letter stream |
| `STREAM_CONCURRENCY` | `4` | How many events one consumer handles at once |
| `STREAM_HANDLER_TIMEOUT` | `10s` | The limit of handling one; shorter than `STREAM_CLAIM_IDLE` |
| `LEASE_TTL` | `30s` | How long a replica that crashed keeps its scheduled jobs before another takes them over; at least `1s` |
| `RATE_LIMIT_PUBLIC` | `120/min` | Requests of one client address on the `/v1` routes; `N/s`, `N/min` or `N/h`, as for the three below |
| `RATE_LIMIT_LOGIN` | `10/min` | Requests of one client address on the public `/v1/auth` routes |
| `RATE_LIMIT_CHECKOUT` | `10/min` | Previews and checkouts of one customer |
| `RATE_LIMIT_PAYMENT` | `10/min` | Payments started by one customer |
| `IDEMPOTENCY_TTL` | `24h` | How long an answer is kept for the repeats of its request |
| `IDEMPOTENCY_LOCK_TTL` | `30s` | How long a request that crashed holds its key; at least `1s` and shorter than `IDEMPOTENCY_TTL` |
| `MAIL_SMTP_ADDR` | `localhost:1025` | Host and port of the SMTP server. The default is Mailpit from `deployment/compose.yml`, whose inbox is at `http://localhost:8025` |
| `MAIL_FROM` | `no-reply@example.com` | The sender of every message, with an optional display name such as `Store <store@example.com>` |
| `MAIL_SMTP_USERNAME` | none | Authenticates with PLAIN when set; sent only over STARTTLS or to the local host |
| `MAIL_SMTP_PASSWORD` | none | The password for `MAIL_SMTP_USERNAME` |
| `MAIL_SMTP_STARTTLS` | `false` | `true` upgrades the connection with STARTTLS and fails when the server does not offer it |
| `MAIL_TIMEOUT` | `10s` | The limit of one delivery as a whole |
| `MAIL_QUEUE_SIZE` | `100` | Messages held in memory before new ones are dropped; at most `10000`. The emails about orders do not go through this queue |
| `ARTICLE_DEFAULT_PAGE_SIZE` | `20` | Articles in a list that asks for no `limit` |
| `ARTICLE_MAX_PAGE_SIZE` | `100` | The most articles a list returns; not below `ARTICLE_DEFAULT_PAGE_SIZE` |
| `ACCOUNT_JWT_SECRET` | required | Signs and verifies access tokens (HS256); at least 32 bytes, random, kept secret; the development value of `.env.example` is refused in production |
| `ACCOUNT_JWT_ISSUER` | `go-rest-boilerplate` | The `iss` claim of an access token |
| `ACCOUNT_JWT_AUDIENCE` | `go-rest-boilerplate` | The `aud` claim of an access token |
| `ACCOUNT_ACCESS_TTL` | `15m` | Lifetime of an access token, which stays valid until then after a sign-out; at least `1m` |
| `ACCOUNT_REFRESH_TTL` | `720h` | Lifetime of a refresh token; at least `1m` |
| `ACCOUNT_REFRESH_REUSE_GRACE` | `10s` | How long after a refresh the spent token may come again without being taken as stolen |
| `ACCOUNT_CODE_TTL` | `10m` | Lifetime of an email verification code; at least `1m` |
| `ACCOUNT_CODE_ATTEMPTS` | `5` | Wrong guesses that end a verification code |
| `ACCOUNT_RESET_TTL` | `30m` | Lifetime of a password reset token; at least `1m` |
| `ACCOUNT_RESEND_COOLDOWN` | `60s` | How long after a verification code or a reset token was issued a request for another one answers as usual but issues and mails nothing; shorter than `ACCOUNT_CODE_TTL` and `ACCOUNT_RESET_TTL` |
| `ACCOUNT_BCRYPT_COST` | `12` | From 10 to 14 |
| `ACCOUNT_LOGIN_ATTEMPTS` | `5` | Failed sign-ins in a row that lock an account |
| `ACCOUNT_LOCKOUT` | `15m` | How long a locked account stays locked |
| `CATALOG_CURRENCY` | `USD` | The store's one currency (ISO 4217), in whose minor unit every price is |
| `CATALOG_CACHE_TTL` | `60s` | How long a cached product or first page of a category lives |
| `CATALOG_DEFAULT_PAGE_SIZE` | `20` | Products in a list that asks for no `limit` |
| `CATALOG_MAX_PAGE_SIZE` | `100` | The most products a list returns; not below `CATALOG_DEFAULT_PAGE_SIZE` |
| `CART_TTL` | `720h` | How long a cart is kept after its last change |
| `VOUCHER_DEFAULT_PAGE_SIZE` | `20` | Vouchers in a list that asks for no `limit` |
| `VOUCHER_MAX_PAGE_SIZE` | `100` | The most vouchers a list returns; not below `VOUCHER_DEFAULT_PAGE_SIZE` |
| `ORDER_PAYMENT_WINDOW` | `15m` | How long a customer has to pay an order before it is cancelled; at least `1m` |
| `ORDER_DEFAULT_PAGE_SIZE` | `20` | Orders in a list that asks for no `limit` |
| `ORDER_MAX_PAGE_SIZE` | `100` | The most orders a list returns; not below `ORDER_DEFAULT_PAGE_SIZE` |
| `PAYMENT_PROVIDER_URL` | `http://localhost:8090` | The payment provider's API; the default is `make run-fakepay` |
| `PAYMENT_PROVIDER_API_KEY` | required | The key for it; the development value of `.env.example` is refused in production |
| `PAYMENT_CALL_TIMEOUT` | `5s` | What a call to it may take, its retries included |
| `PAYMENT_CALL_RETRIES` | `2` | How often a call is sent again after a failure that may pass |
| `PAYMENT_CALL_BACKOFF` | `200ms` | The wait before the first retry; it doubles after each |
| `PAYMENT_WEBHOOK_SECRET` | required | What the provider signs its webhooks with; the development value of `.env.example` is refused in production |
| `PAYMENT_WEBHOOK_TOLERANCE` | `5m` | How far the time a webhook was signed at may be from now |
| `PAYMENT_RECONCILE_AFTER` | `2m` | How long the provider has to say what became of a payment before it is asked |
| `REVIEW_DEFAULT_PAGE_SIZE` | `20` | Reviews in a list that asks for no `limit` |
| `REVIEW_MAX_PAGE_SIZE` | `100` | The most reviews a list returns; not below `REVIEW_DEFAULT_PAGE_SIZE` |
| `FAKEPAY_ADDR` | `:8090` | `cmd/fakepay` only, as the six below: where it listens |
| `FAKEPAY_PUBLIC_URL` | `http://localhost:8090` | Where a buyer reaches it |
| `FAKEPAY_API_KEY` | required | The payment module's `PAYMENT_PROVIDER_API_KEY` |
| `FAKEPAY_WEBHOOK_URL` | `http://localhost:8080/v1/payments/webhook` | Where its webhooks go |
| `FAKEPAY_WEBHOOK_SECRET` | required | The payment module's `PAYMENT_WEBHOOK_SECRET` |
| `FAKEPAY_WEBHOOK_DELAY` | `60s` | How long the webhook of `tok_delayed` waits |
| `FAKEPAY_DUPLICATE_WEBHOOKS` | `false` | `true` sends every webhook twice |
| `SEED_STAFF_EMAIL` | `staff@example.com` | Local development only: the email of the member of staff `make seed` creates |
| `SEED_STAFF_PASSWORD` | `staff-password` | Local development only: their password, 8 to 72 bytes |
| `SEED_CUSTOMER_EMAIL` | `customer@example.com` | Local development only: the email of the customer `make seed` creates |
| `SEED_CUSTOMER_PASSWORD` | `customer-password` | Local development only: their password, 8 to 72 bytes |

A setting whose name starts with a module's name, such as `ARTICLE_`, belongs to that module and is read by
its `config.go`. The settings from `REDIS_` to `MAIL_` are read by the platform package of that name, not by
`internal/platform/config`; the `FAKEPAY_` settings belong to `cmd/fakepay` and the `SEED_` settings to
`cmd/seed`. Every invalid or missing setting is reported at start-up in one error.

The request log keeps what clients send, addresses included. In production, add `phone` and `street` to
`LOG_REDACT_KEYS`.

`cmd/seed` and `cmd/fakepay` are for development only: the production image, the default target of
`deployment/Dockerfile`, contains neither, and the seed refuses to run with `APP_ENV=production`.

## API

| Method | Path | Who | Success |
|---|---|---|---|
| GET | `/health` | anyone | 200 while the process serves |
| GET | `/ready` | anyone | 200 when the database and Redis answer, 503 otherwise |
| POST | `/v1/auth/register` | anyone | 201, an unverified user; the code goes by email |
| POST | `/v1/auth/verification/resend` | anyone | 202 |
| POST | `/v1/auth/verification` | anyone | 204 |
| POST | `/v1/auth/login` | anyone | 200, an access token and a refresh token |
| POST | `/v1/auth/refresh` | anyone | 200, the next pair |
| POST | `/v1/auth/logout` | anyone | 204 |
| POST | `/v1/auth/password/forgot` | anyone | 202; the reset token goes by email |
| POST | `/v1/auth/password/reset` | anyone | 204 |
| POST | `/v1/auth/password/change` | signed in | 200, a new pair |
| GET | `/v1/users/me` | signed in | 200 |
| GET, POST | `/v1/account/addresses` | signed in | 200, the caller's addresses; 201, a new one |
| PUT, DELETE | `/v1/account/addresses/{id}` | signed in | 200; 204 |
| GET | `/v1/products?category=&min_price=&max_price=&q=&sort=&limit=&offset=` | anyone | 200, the products for sale |
| GET | `/v1/products/{id}` | anyone | 200 |
| POST | `/v1/products` | staff | 201 |
| PUT, DELETE | `/v1/products/{id}` | staff | 200; 204, out of sale |
| GET | `/v1/categories` | anyone | 200, the category tree |
| POST | `/v1/categories` | staff | 201 |
| PUT, DELETE | `/v1/categories/{id}` | staff | 200; 204 |
| GET | `/v1/products/{id}/stock` | anyone | 200, the units available |
| PUT | `/v1/products/{id}/stock` | staff | 200, the units on hand counted anew |
| GET, POST | `/v1/vouchers` | staff | 200, the vouchers with their use; 201, a new one |
| GET, DELETE | `/v1/cart` | customer | 200, the cart at the prices of now; 204, emptied |
| PUT | `/v1/cart/items/{product_id}` | customer | 200, the cart with that quantity |
| POST | `/v1/checkout/preview` | customer | 200, what a checkout would cost now |
| POST | `/v1/checkout` | customer | 201, the pending order; needs an `Idempotency-Key` |
| GET | `/v1/orders?limit=&offset=` | signed in | 200, the caller's orders, or everyone's for staff, newest first |
| GET | `/v1/orders/{id}` | signed in | 200, the caller's order, or anyone's for staff |
| POST | `/v1/orders/{id}/cancel` | signed in | 200, the cancelled order |
| POST | `/v1/orders/{id}/payment` | customer | 201, the payment and where to confirm it; needs an `Idempotency-Key` |
| GET | `/v1/orders/{id}/payment` | signed in | 200, the order's payments |
| POST | `/v1/payments/webhook` | the provider | 200; proven by a signature |
| GET | `/v1/articles?limit=&offset=` | anyone | 200, published articles, newest first |
| GET | `/v1/articles/{id}` | anyone | 200 for a published article, 404 for a draft |
| POST | `/v1/articles` | staff | 201 with `Location` |
| GET | `/v1/articles/drafts?limit=&offset=` | staff | 200, drafts, newest first |
| GET | `/v1/articles/drafts/{id}` | staff | 200 for a draft |
| PATCH, DELETE | `/v1/articles/{id}` | staff | 200; 204 |
| POST | `/v1/articles/{id}/publish` | staff | 200 |

A signed-in request carries `Authorization: Bearer <access_token>`; without a valid one it answers 401
`unauthenticated`, and without the role it needs, 403 `forbidden`. Every `/v1` endpoint but the webhook
answers 429 `rate_limited` with `Retry-After` when its caller is over a limit.

### Staff in production

Everyone who registers is a customer, and no endpoint grants a role. In production, a user registers and
verifies their email like anyone else, then an operator makes them staff with one SQL statement on the `users`
table of the `account` module:

```sql
UPDATE users SET roles = '{staff}' WHERE email = 'ada@example.com';
```

Emails are stored in lower case. The role takes effect at the user's next sign-in or refresh; an access token
already issued keeps the roles it was issued with until it expires (`ACCOUNT_ACCESS_TTL`).

### Errors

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
cards of the modules, linked [above](#what-it-adds-to-master), and in the OpenAPI document at
`/swagger/doc.json`.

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
cmd/server, cmd/migrate     the API with its background work, and the migrations
cmd/fakepay                 the fake payment provider, for development
cmd/streams                 the operator's tool that replays dead letters
cmd/seed                    development seed data: two accounts and a small store
internal/app                composition root: process lifecycle, modules, route map, middleware
internal/modules/article    the reference module: domain, usecase, transport/rest, gateway/postgres,
                            gateway/eventbus, contract, api.go
internal/modules/*          account, catalog, inventory, voucher, cart, order, payment, report, review and
                            notification: the store, laid out as article is, with transport/event for the
                            events they react to and transport/cron for their jobs
internal/fakepay            what cmd/fakepay runs; nothing else may import it
internal/platform/*         config, logger, errstack, telemetry, buildinfo, requestid, id, random, clock,
                            validate, database, migrate, httpserver, auth (and auth/jwt), password, mailer,
                            events, lifecycle, lease, cron, httpclient; and, in this line, redis, outbox, inbox,
                            stream, ratelimit, idempotency, cache
internal/archtest           the import rules as a test
internal/testenv            Postgres and Redis for integration tests
migrations/                 SQL migrations, embedded into the migrate binary
api/openapi                 generated OpenAPI document
deployment/                 Dockerfile (with fakepay and seed targets), compose.yml (with Redis, Mailpit and
                            fakepay) and the OpenTelemetry Collector configuration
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
Postgres and Redis in Docker.

- **Unit tests** are table-driven, one test function per unit, with gomock mocks generated by `make generate`.
- **Integration tests** carry the build tag `integration`. Each test binary starts one Postgres and one Redis
  container, and each test gets a database of its own in each. Those of `internal/app` buy products from end
  to end, with the relays, the consumers and the fake provider running beside them.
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
