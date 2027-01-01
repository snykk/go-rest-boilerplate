# Module: inventory

How many units of each product the store has, and the units it holds for orders until they are paid or
cancelled. No two orders ever hold the same unit.

## Endpoints

All under `/v1`; errors are RFC 9457 problems. `RegisterRoutes(read, write)` puts the read on `read` and the
count on `write`, which `internal/app` puts behind `auth.Authenticate` and the `staff` role.

| Group | Method | Path | Success | Errors |
|---|---|---|---|---|
| read | GET | `/products/{id}/stock` | 200, `available` and `in_stock` | 404 `not_found` |
| write | PUT | `/products/{id}/stock` | 200, `on_hand`, `reserved` and `available` | 400 `malformed_json`, 401 `unauthenticated`, 403 `forbidden`, 404 `not_found`, 413 `body_too_large`, 422 `validation_failed` |

Every endpoint also answers 429 `rate_limited`. An `{id}` that is not a UUID answers 404 without reaching the
database.

The module has no settings.

## Rules

- `available` is what is on hand minus what is reserved, never below 0. A count (`PUT`) replaces the units on
  hand, from 0 to 1,000,000, and keeps the reserved ones, so a count that finds fewer than are reserved leaves
  none available.
- A product nobody counted has no stock. Whether a product exists is for the catalog to say.
- A reservation holds the items of one order, all or none of them, in one state:

  ```
  held ──the order is placed──► ordered ──it is paid──► committed ──it is refunded──► restocked
    │                             │
    │ its time runs out           └──it is cancelled──► released
    ▼
  released
  ```

  Units of a `held` or `ordered` reservation count as reserved; those of a `committed` one have left the
  store, and a refund puts them back on hand.
- `held` means that nobody has seen the order yet. The job `inventory.release-expired` releases it once its
  time runs out, for a checkout that died before it wrote the order. It never touches an `ordered` one, which
  stays while the order can still be paid.
- Events may arrive late, twice or out of order. A payment also commits a `held` reservation, since it implies
  the order. A state already past an event is left alone, and an event handled before changes nothing: its ID
  is recorded in `inventory_inbox` in the transaction of the change.
- A refund implies a payment. One that arrives before it fails and is tried again until the reservation is
  `committed`.
- A change that takes a product from no available unit to at least one announces it, in the transaction of the
  change: a count, a cancelled, expired or refunded order, and a checkout that failed after it reserved. A
  product that had units available is not announced again.
- A payment for a `released` reservation still takes the units off the stock, below 0 if need be: the
  customer has paid. It is logged at ERROR as `oversold` with the order's ID and counted, so staff can act.

## Events

Published on the stream `events.inventory`, each written to `inventory_outbox` in the transaction of the
change it announces and carried to Redis by the module's relay (`Relay()`). Delivery is at least once.

| Type | When | Payload in `contract/` |
|---|---|---|
| `stock.available` | A product of which no unit was available has some | `StockAvailable`: the product and how many units are available |

Read from the order module's stream `events.order` in the consumer group `inventory` (`Consumer()`, which
`internal/app` runs). An event of another type is passed over; one that fails is tried again, and after
`STREAM_MAX_DELIVERIES` times moved to the dead letter stream `events.order.dead`.

| Type | Effect |
|---|---|
| `order.placed` | The reservation is `ordered`: kept while the order can be paid |
| `order.paid` | The reservation is `committed`: its units have left the store |
| `order.cancelled` | The reservation is `released` |
| `order.refunded` | The `committed` reservation is `restocked`: its units are on hand again |

## Tables

`stock`, a row per product ever counted: `product_id` (primary key), `on_hand`, `reserved`.

`reservations`, a row per order: `order_id` (primary key), `state`, `expires_at`; the partial index
`reservations_held_expires_at_idx` serves the job. `reservation_items`: `order_id`, `product_id` (together the
primary key), `quantity`.

`inventory_outbox`, the events to publish, and `inventory_inbox`, those already handled, with the layouts
`internal/platform/outbox` and `internal/platform/inbox` ask for.

Every write locks the reservation first and then the stock of its products in the order of their IDs, so
checkouts that share products wait for each other and never deadlock.

## Public API

- `contract/`: the event above, `Item` (product ID, quantity) and `OutOfStockError`, which names the products
  that lack stock. Standard library only.
- `api.go`: `(*Module).API()` returns `API`. `Reserve(ctx, orderID, items, expiresAt)` holds the items, all
  or none; again for the same order, it changes nothing. `Release(ctx, orderID)` gives them back when the
  checkout fails before the order is placed.
- `(*Module).Relay()` returns the component that publishes the events, `(*Module).Jobs()` the scheduled job
  and `(*Module).Consumer()` the component that handles the events of orders; `internal/app` runs them.

## Metrics

| Counter | Counts |
|---|---|
| `stock_outs_total` | Reservations refused for lack of stock |
| `stock_oversold_total` | Paid orders whose reservation had been released |

## Dependencies

`catalog`, asked through `gateway/catalog/` whether a product exists.

## Reading order

1. `domain/`: `stock.go`, `reservation.go`, then `errors.go`.
2. `usecase/ports.go`, `reservation.go`, then `reserve.go`, `commit.go` and `announce.go`.
3. `gateway/postgres/`: `reservation_repo.go`, `reservation_create.go`, then `reservation_update.go`.
4. `transport/rest/`, `transport/cron/` and `transport/event/`.
5. `contract/` and `api.go`: what other modules see.
6. `metered.go`, then `module.go`.
