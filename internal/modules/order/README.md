# Module: order

The orders of the store: what a customer's cart costs now, the checkout that turns it into an order, and what
becomes of the order until it is delivered, cancelled or refunded.

## Endpoints

All under `/v1`; errors are RFC 9457 problems. `RegisterRoutes(orders, staff, preview, checkout)` puts them on
four groups, which `internal/app` puts behind `auth.Authenticate`. `staff` also needs the `staff` role. The
two checkout groups need the `customer` role and count together against `RATE_LIMIT_CHECKOUT` per customer;
`checkout` also requires an `Idempotency-Key`.

| Group | Method | Path | Success | Errors |
|---|---|---|---|---|
| preview | POST | `/checkout/preview` | 200, what a checkout would cost now | 400 `malformed_json`, 409 `cart_empty`, `product_unavailable`, `voucher_exhausted` or `voucher_already_used`, 413 `body_too_large`, 422 `validation_failed` |
| checkout | POST | `/checkout` | 201, the pending order | the errors of the preview, and 400 `idempotency_key_required` or `invalid_idempotency_key`, 409 `out_of_stock` or `idempotency_key_in_use`, 422 `idempotency_key_reused`, 503 `unavailable` |
| orders | GET | `/orders` | 200, a page of the caller's orders, newest first | 400 `invalid_query` |
| orders | GET | `/orders/{id}` | 200, the order | 404 `not_found` |
| orders | POST | `/orders/{id}/cancel` | 200, the order, `cancelled` or `refund_pending` | 404 `not_found`, 409 `invalid_transition` |
| staff | POST | `/orders/{id}/ship` | 200, the shipped order | 400 `malformed_json`, 404 `not_found`, 409 `invalid_transition`, 413 `body_too_large`, 422 `validation_failed` |
| staff | POST | `/orders/{id}/deliver` | 200, the delivered order | 404 `not_found`, 409 `invalid_transition` |

Every endpoint also answers 401 `unauthenticated` and 429 `rate_limited`, and those on `staff`, `preview` and
`checkout` 403 `forbidden`. `GET /orders` takes `state`, `limit` and `offset`: `?state=paid` is what staff
have to ship, and `?state=refund_pending` what still owes a customer money. Staff read, list and cancel
everyone's orders through the same endpoints; to a customer, another customer's order is `not_found`. An
`{id}` that is not a UUID answers 404 without reaching the database.

## Settings

Read by `config.go`; the application reports an invalid value at start-up.

| Variable | Default | Notes |
|---|---|---|
| `ORDER_PAYMENT_WINDOW` | `15m` | How long a customer has to pay an order; at least `1m` |
| `ORDER_DEFAULT_PAGE_SIZE` | `20` | Orders in a list that asks for no `limit` |
| `ORDER_MAX_PAGE_SIZE` | `100` | The most orders a list returns; a larger `limit` is lowered to it |

## Rules

- A checkout asks the other modules in this order, and stops at the first that refuses:
  1. `cart` for the items, and `catalog` for their names and prices now, never from a cache;
  2. `account` for the address, which must be the customer's;
  3. `voucher` to hold a use of the voucher, when the request names one;
  4. `inventory` to reserve every item, all or none;
  5. then the order and its `order.placed` event are written in one transaction.
- When a later step fails, the checkout gives back what the earlier ones held, even when the client has gone.
  What it cannot give back, such as after a crash, `voucher` and `inventory` release themselves once the
  payment window has passed. No transaction is ever open across two modules.
- An order keeps a copy of the products' names and prices, of the address and of the discount: a later change
  of any of them changes nothing in it.
- An order's `total` is its `subtotal` less the `discount`, in the minor unit of the store's one currency. A
  voucher can take it down to 0.
- An order is in one state, and its `history` says when it entered each and why:

  ```
  pending ──a payment succeeds──► paid ──staff──► shipped ──staff──► delivered
     │                              │
     │                              └──customer or staff──► refund_pending ──the money went back──► refunded
     │
     └──customer, staff, or its time runs out──► cancelled
  ```

- A payment that succeeds makes a pending order paid, even past `expires_at`: until `order.expire` cancels it,
  the order still holds its stock. One that fails is noted in the `history` with its reason, and the order can
  be paid again.
- A payment that succeeds after the order was cancelled does not bring it back. It is recorded on the order,
  as `payment_id` and in the `history`, and in the same transaction `order.refund_requested` asks `payment` to
  give the money back. Once it did, the `history` says `payment refunded`.
- A paid order can be cancelled until it is shipped. It is then `refund_pending`, and in the same transaction
  `order.refund_requested` asks `payment` for the order's `total` back. Once the money went back the order is
  `refunded` and `order.refunded` says so, which gives its stock and its voucher back. Until then both stay
  used, and no `order.cancelled` is published: that one is for orders nobody paid.
- An order stays `refund_pending` for as long as the provider makes no refund. Its payment says why, at
  `GET /v1/orders/{id}/payment`. Staff replay the dead letter as the card of `payment` says; the order is
  `refunded` once the provider made it.
- Staff ship a paid order with a `tracking` of 1 to 100 characters, such as a carrier and its number or a
  link, and record when it was delivered. The module asks no carrier, and a tracking is not changed
  afterwards.
- An event about a payment is applied once, however often it is delivered.
- `expires_at` is the payment window after the order was placed. The job `order.expire` cancels the orders
  past it every minute, 500 at most each time.
- The cart is not emptied by the checkout itself but by the event, so it still holds the items for a moment.

## Events

Published on the stream `events.order`, each written to `order_outbox` in the transaction of the change it
announces and carried to Redis by the module's relay (`Relay()`). Delivery is at least once.

| Type | When | Payload in `contract/` |
|---|---|---|
| `order.placed` | A checkout succeeded | `OrderPlaced`: the lines, the amounts and the voucher's code |
| `order.paid` | A payment made a pending order paid | `OrderPaid`: the lines, the amounts and the payment's ID |
| `order.cancelled` | A pending order was cancelled | `OrderCancelled`: the `reason`, `expired`, `customer` or `staff` |
| `order.refund_requested` | A paid order was cancelled, or a payment succeeded after the order was | `OrderRefundRequested`: the payment, the amount and the `reason`, `customer` or `staff`, or `order_cancelled` for the late payment |
| `order.refunded` | The money of a paid order that was cancelled went back; never for a late payment | `OrderRefunded`: the payment and the amount |
| `order.shipped` | Staff shipped a paid order | `OrderShipped`: the tracking |
| `order.delivered` | A shipped order reached its customer | `OrderDelivered`: the lines |

Read from the payment module's stream `events.payment` in the consumer group `order` (`Consumer()`). An event
of another type is passed over; one that fails is tried again, and after `STREAM_MAX_DELIVERIES` times moved
to the dead letter stream `events.payment.dead`.

| Type | Effect |
|---|---|
| `payment.succeeded` | The order is `paid`, or, once cancelled, its refund is requested |
| `payment.failed` | The failure and its reason are in the order's `history` |
| `payment.refund_succeeded` | An order that is `refund_pending` is `refunded`; on a cancelled one the refund is in its `history` |

## Schema

`orders`: `id` (UUIDv7), `account_id`, `state`, the amounts (`currency`, `subtotal`, `voucher_code`, empty for
none, `discount`, `total`), the address (`recipient`, `phone`, `street`, `city`, `postal_code`,
`delivery_note`), `payment_id`, empty until a payment succeeds, `tracking`, empty until it is shipped,
`placed_at`, `expires_at`. Partial index `orders_pending_expires_at_idx` serves the expiry job, and
`orders_state_placed_at_idx` the lists of one state.

`order_lines`: `order_id` and `position` (together the primary key), `product_id`, `name`, `quantity`,
`unit_price`. `order_history`: `order_id` and `position`, `state`, `note`, `at`. Both go with their order.

`order_outbox`, the events to publish, and `order_inbox`, those already handled, with the layouts
`internal/platform/outbox` and `internal/platform/inbox` ask for.

Every change locks the order's row first, so of a payment, a cancel, an expiry and a shipment at the same
moment one wins.

## Metrics

| Counter | Counts |
|---|---|
| `orders_placed_total` | Orders placed |
| `orders_paid_total` | Orders paid |
| `revenue_minor_units_total` | What the paid orders cost, by `currency` |
| `orders_cancelled_total` | Orders cancelled before they were paid, by `reason` |

## Public API

- `contract/`: the events above, `Payable` (total, currency), `ErrNotFound` and `ErrNotPayable`. Standard
  library only.
- `api.go`: `(*Module).API()` returns `API`, whose `Payable(ctx, accountID, orderID)` returns what an order
  costs while it is pending and its time is not over, and whose `HasDelivered(ctx, accountID, productID)` says
  whether the account has a delivered order with the product.
- `(*Module).Jobs()` returns the scheduled job, `(*Module).Relay()` the component that publishes the events
  and `(*Module).Consumer()` the one that handles those about payments; `internal/app` runs them.

## Dependencies

`account`, `cart`, `catalog`, `inventory` and `voucher`, each asked through its `API` by a gateway of the same
name under `gateway/`, which translates their `contract/` into the module's own terms. Of `payment` it knows
only the events: `payment` asks `order` what an order costs, never the other way round.

## Reading order

1. `domain/`: `order.go`, then `errors.go`.
2. `usecase/ports.go`, `order.go`, then `checkout.go`, `mark_paid.go`, `record_refund.go`,
   `cancel_order.go`, `expire_orders.go`, `ship_order.go` and `deliver_order.go`.
3. `gateway/voucher/vouchers.go`, for one of the five modules it asks, and `gateway/postgres/`:
   `order_repo.go`, `order_update.go`, `events.go` and `unit_of_work.go`.
4. `transport/rest/`, `transport/cron/` and `transport/event/`.
5. `contract/` and `api.go`: what other modules see.
6. `module.go`.
