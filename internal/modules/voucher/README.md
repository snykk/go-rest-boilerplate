# Module: voucher

The discounts the store offers by code, and the uses of them that orders hold until they are paid or
cancelled. No voucher is ever held beyond its quota, however many orders ask at once.

## Endpoints

All under `/v1`; errors are RFC 9457 problems. `RegisterRoutes(staff)` puts both on `staff`, which
`internal/app` puts behind `auth.Authenticate` and the `staff` role. Customers meet vouchers at checkout, not
here.

| Method | Path | Success | Errors |
|---|---|---|---|
| POST | `/vouchers` | 201, the voucher | 400 `malformed_json`, 409 `voucher_code_taken`, 413 `body_too_large`, 422 `validation_failed` |
| GET | `/vouchers` | 200, a page of vouchers with their use, newest first | 400 `invalid_query` |

Both also answer 401 `unauthenticated`, 403 `forbidden` and 429 `rate_limited`. `GET` takes `limit` and
`offset`.

## Settings

Read by `config.go`; the application reports an invalid value at start-up.

| Variable | Default | Notes |
|---|---|---|
| `VOUCHER_DEFAULT_PAGE_SIZE` | `20` | Vouchers in a list that asks for no `limit` |
| `VOUCHER_MAX_PAGE_SIZE` | `100` | The most vouchers a list returns; a larger `limit` is lowered to it |

## Rules

- `code`: 1 to 32 characters of `A-Z`, `0-9` and `-`, unique. It is stored in upper case and matches in any
  case.
- A `percent` voucher takes `value` percent (1 to 100) off the subtotal, rounded down, up to `max_discount`
  when it has one. A `fixed` one takes `value` off in the minor unit of the store's currency. Neither takes
  more than the subtotal.
- It applies from `valid_from` until just before `valid_until`, to a subtotal of `min_subtotal` or more, for
  `quota` orders in all and `per_account` of one account (1 when absent). Its terms never change once it
  exists.
- An order holds one use of one voucher, in one state, with the discount it was given:

  ```
  held ──the order is placed──► ordered ──it is paid──► redeemed ──it is refunded──► returned
    │                             │
    │ its time runs out           └──it is cancelled──► released
    ▼
  released
  ```

  Every hold but a `released` and a `returned` one counts against the quota and the account's limit, so a
  customer whose order was refunded can use the voucher again.
- `held` means that nobody has seen the order yet. The job `voucher.release-expired` releases it once its time
  runs out, for a checkout that died before it wrote the order. It never touches an `ordered` one, which stays
  while the order can still be paid.
- A payment redeems the use even when it had been released, since the customer paid the discounted price. The
  voucher may then be used beyond its quota: that is logged at ERROR as `voucher overused` and counted.
- A refund implies a payment. One that arrives before it fails and is tried again until the use is `redeemed`.
- An event about an order is applied once, however often it is delivered, and one about an order with no
  voucher changes nothing.

## Events

Read from the order module's stream `events.order` in the consumer group `voucher` (`Consumer()`, which
`internal/app` runs). An event of another type is passed over; one that fails is tried again, and after
`STREAM_MAX_DELIVERIES` times moved to the dead letter stream `events.order.dead`.

| Type | Effect |
|---|---|
| `order.placed` | The use is `ordered`: kept while the order can be paid |
| `order.paid` | The use is `redeemed` |
| `order.cancelled` | The use is `released` |
| `order.refunded` | The `redeemed` use is `returned` |

## Schema

`vouchers`: `id` (UUIDv7), the terms (`code`, `kind`, `value`, `min_subtotal`, `max_discount`, `valid_from`,
`valid_until`, `quota`, `per_account`), the uses counted (`held`, `redeemed`) and `created_at`. The unique
index `vouchers_code_key` keeps a code to one voucher, and `vouchers_created_at_idx` serves the list.

`voucher_holds`, a row per order that uses a voucher: `order_id` (primary key), `voucher_id`, `account_id`,
`discount`, `state`, `expires_at`. An index serves the account's limit, and the partial index
`voucher_holds_held_expires_at_idx` the job.

`voucher_inbox`, the events handled, with the layout `internal/platform/inbox` asks for.

A hold is made under the row lock of its voucher, so orders that ask for the last use wait for each other and
one gets it.

## Public API

- `contract/`: `Discount` (code, amount), `HoldRequest`, and the reasons a voucher is refused: `ErrNotFound`,
  `ErrNotApplicable`, `ErrExhausted` and `ErrAccountLimit`.
- `api.go`: `(*Module).API()` returns `API`. `Quote(ctx, code, accountID, subtotal)` returns the discount
  without holding anything. `Hold(ctx, request)` holds a use for an order; again for the same order, it
  returns the discount held. `Release(ctx, orderID)` gives the use back when the checkout fails before the
  order is placed.

## Metrics

| Counter | Counts |
|---|---|
| `voucher_overused_total` | Paid orders whose voucher had been released |

## Dependencies

None on other modules. The amounts are in the minor unit of the catalog's currency, which this module never
names.

## Reading order

1. `domain/`: `voucher.go`, `hold.go`, then `errors.go`.
2. `usecase/ports.go`, `hold.go`, then `hold_voucher.go` and `redeem.go`.
3. `gateway/postgres/`: `hold_repo.go`, `hold_create.go`, then `hold_update.go`.
4. `transport/rest/`, `transport/cron/` and `transport/event/`.
5. `contract/contract.go` and `api.go`: what other modules see.
6. `metered.go`, then `module.go`.
