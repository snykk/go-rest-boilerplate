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
- **Accounts**: the standard example's `identity` module, copied as `account`, with registration, email
  verification, sign-in, rotating refresh tokens, and password resets and changes. Its roles are `customer`,
  which every registration gets, and `staff`, which only an operator grants. A customer keeps up to 10
  shipping addresses under `/v1/account/addresses`. Requests are limited per client address on every `/v1`
  route, and more tightly on the public account routes. The core's articles are the store's news pages, which
  only staff write.
- **A store's catalog, stock, vouchers and carts**: anyone browses products by category, price and name,
  in one currency that a setting names, with the busiest reads cached in Redis; staff manage the products,
  a tree of categories one level deep, the stock and the vouchers. Stock and vouchers are reserved for an
  order all or none, under row locks, so concurrent orders never take the same unit or pass a voucher's
  quota, and a job on one replica gives back what an order that was never placed still held. A voucher
  takes a percentage or a fixed amount off, within its dates, its minimum and its limit per account. A
  customer's cart holds up to 50 products and is priced from the catalog on every read.
- **Checkout**: a customer previews what the cart costs with a voucher, then checks it out into an order
  at the prices of now, to one of their addresses. A checkout reserves the stock and holds the voucher
  first and gives both back when it fails; it carries an `Idempotency-Key`, so a repeat gets the first
  answer instead of a second order, and is limited per customer. An order is cancelled by its customer, by
  staff, or on its own when it is not paid within `ORDER_PAYMENT_WINDOW`. Each placed or cancelled order
  is announced by an event written in the order's own transaction and carried over Redis Streams, from
  which the stock and the vouchers are kept or given back, and the ordered units leave the cart, once
  each.
- **Payment**: a customer pays an order at a payment provider, a fake one that `cmd/fakepay` runs in
  development, whose tokens decide how a payment ends. The provider tells the store by webhook, which counts
  only with its signature of the last minutes, and once however often it comes. An order has one payment at a
  time, and a declined one can be followed by another. A payment that succeeds makes the order paid, sells
  its stock and uses up its voucher, also when it comes after the order's time but before the order is
  cancelled; one that comes after the cancel is recorded on the order for staff. The customer gets an email
  when an order is paid or cancelled, which is tried again when the mail server does not take it.
- **Seed data and a smoke test**: `make seed`, or the compose profile `seed`, fills a development database
  with a member of staff, a customer with an address, products with their stock and two vouchers, and refuses
  to run in production. CI starts the compose stack, seeds it, and buys a product from the cart to the
  confirmation email. The README says what the line adds to `master`, how a purchase travels, and which
  commands try it.
