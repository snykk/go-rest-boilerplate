# Module: payment

Takes the money for the store's orders through a payment provider, here the fake one of `cmd/fakepay`: it
starts a payment, the buyer confirms it at the provider, and the provider's signed webhook says what became of
it. When no webhook comes, a job asks the provider.

## Endpoints

All under `/v1`; errors are RFC 9457 problems. `RegisterRoutes(orders, pay, webhook)` puts them on three
groups. `internal/app` puts the first two behind `auth.Authenticate`; `pay` also needs the `customer` role and
an `Idempotency-Key`, and counts against `RATE_LIMIT_PAYMENT` per customer. The webhook needs no token and has
no rate limit, since the provider sends all of them from a few addresses; its body has 64 KiB at most.

| Group | Method | Path | Success | Errors |
|---|---|---|---|---|
| pay | POST | `/orders/{id}/payment` | 201, the payment with the `confirm_url` | 400 `idempotency_key_required` or `invalid_idempotency_key`, 403 `forbidden`, 404 `not_found`, 409 `order_not_payable` or `idempotency_key_in_use`, 422 `idempotency_key_reused`, 503 `payment_provider_unavailable` or `unavailable` |
| orders | GET | `/orders/{id}/payment` | 200, every payment of the order, newest first | 404 `not_found`, also when there is none |
| webhook | POST | `/payments/webhook` | 200, also for an event that changes nothing | 400 `malformed_json`, 401 `invalid_signature`, 413 `body_too_large` |

The first two also answer 401 `unauthenticated` and 429 `rate_limited`. Staff read everyone's payments through
the same endpoint; to a customer, another customer's order is `not_found`. An `{id}` that is not a UUID
answers 404 without reaching the database.

## Settings

Read by `config.go`; the application reports an invalid value at start-up, and in production refuses the
development values of the two secrets that `.env.example` publishes.

| Variable | Default | Notes |
|---|---|---|
| `PAYMENT_PROVIDER_URL` | `http://localhost:8090` | The provider's API |
| `PAYMENT_PROVIDER_API_KEY` | required | The bearer token of the calls to it |
| `PAYMENT_CALL_TIMEOUT` | `5s` | What a call may take, its retries included |
| `PAYMENT_CALL_RETRIES` | `2` | How often a call is sent again after a failure that may pass |
| `PAYMENT_CALL_BACKOFF` | `200ms` | The wait before the first retry; it doubles after each |
| `PAYMENT_WEBHOOK_SECRET` | required | What the provider signs its webhooks with |
| `PAYMENT_WEBHOOK_TOLERANCE` | `5m` | How far the time a webhook was signed at may be from now |
| `PAYMENT_RECONCILE_AFTER` | `2m` | How long the provider has to say what became of a payment before the module asks |

## Rules

- A payment is in one state:

  ```
  created ──the provider knows it──► processing ──paid at the provider────► succeeded
                                         │
                                         └────────failed at the provider──► failed
  ```

- An order has one payment that has not failed, however many requests come at once; a unique index makes sure
  of it. So a customer never pays twice: a payment that waits for the buyer is returned again, a failed one is
  followed by a new one, and after one that succeeded the order is `order_not_payable`.
- The payment is stored before the provider is called, and its ID is the idempotency key of that call. When
  the call or the server fails in between, the next request takes up the same `created` payment, and the
  provider still has one intent for it.
- What an order costs, and whether it can still be paid, is asked from `order` at each request.
- The module trusts the provider, not the buyer's word: nothing the client sends marks a payment as paid.

## Webhook

The provider signs each webhook in the header `Fakepay-Signature: t=<unix seconds>,v1=<hex>`, where the hex is
the HMAC-SHA256, under the shared secret, of the seconds, a dot and the body. The handler checks it first,
in constant time, and refuses one whose time is out of the tolerance, so a recorded webhook cannot be sent
again later.

`payment_intent.succeeded` and `payment_intent.payment_failed` then settle the payment. In one transaction the
event's ID is recorded in `payment_webhook_events`, the payment changes and its own event goes to the outbox,
so a webhook that comes twice settles once. One for a payment that is settled already changes nothing, and one
for an intent the store does not know is logged at WARN; both answer 200, so the provider stops sending them.
Any other type is passed over.

## Reconciliation

A webhook may never come. The job `payment.reconcile` (`Jobs()`) asks the provider every minute about the
payments still `processing` past their `check_at`, 50 at most and the longest due first, and settles those that
were paid or failed exactly as a webhook would; when both come at once, one of them does.

A payment is first asked about `PAYMENT_RECONCILE_AFTER` after it became `processing`. After each question the
next one is a quarter of the payment's age away, and `PAYMENT_RECONCILE_AFTER` at least: every two to four
minutes while its order can be paid, and ever more rarely for one the buyer abandoned, which stays `processing`.
The next question is put off before the provider is asked, so a payment that fails does not come first again.

A payment the provider does not know, such as after a restart of the fake one, stays `processing` and is logged
at WARN: a wrong API key would look the same, and a payment failed by mistake would lose the buyer's money.

## Events

Published on the stream `events.payment`, each written to `payment_outbox` in the transaction of the change it
announces and carried to Redis by the module's relay (`Relay()`). Delivery is at least once.

| Type | When | Payload in `contract/` |
|---|---|---|
| `payment.succeeded` | The provider took the money | `PaymentSucceeded`: the order and the amount |
| `payment.failed` | The provider did not | `PaymentFailed`: the order and the provider's `reason` |

## Schema

`payments`: `id` (UUIDv7), `order_id`, `account_id`, `amount`, `currency`, `state`, `intent_id` and
`confirm_url` (empty while `created`), `failure_reason`, `created_at`, `check_at`. The partial unique index
`payments_order_id_active_key` allows an order one payment that has not failed; `payments_check_at_idx` serves
the job.

`payment_webhook_events`: `event_id`, the provider's, and `seen_at`. `payment_outbox`, the events to publish,
with the layout `internal/platform/outbox` asks for.

## Metrics

| Counter | Counts |
|---|---|
| `payments_total` | Payments the provider settled, by `result`, `succeeded` or `failed` |

## Public API

- `contract/`: the events above. Standard library only.
- `(*Module).Relay()` returns the component that publishes the events, and `(*Module).Jobs()` the scheduled job;
  `internal/app` runs them.

No other module calls this one: they react to its events.

## Dependencies

- `order`, asked through `gateway/order/` what an order costs.
- The payment provider, called by `gateway/fakepay/` over `internal/platform/httpclient`. A real provider
  takes a gateway of its own that implements `usecase.Provider`, and the signature check of its webhooks in
  `transport/rest/signature.go`.

## Reading order

1. `domain/`: `payment.go`, then `errors.go`.
2. `usecase/ports.go`, `payment.go`, then `start_payment.go`, `settle_payment.go` and
   `reconcile_payments.go`.
3. `gateway/fakepay/provider.go`, then `gateway/postgres/`: `payment_repo.go`, `payment_open.go`,
   `webhook_events.go` and `unit_of_work.go`.
4. `transport/rest/`: `signature.go`, `webhook.go`, then the rest; `transport/cron/` and `transport/event/`.
5. `contract/`: what other modules see.
6. `metered.go`, then `module.go`.
