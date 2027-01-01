# Module: report

What the store sold and gave back, day by day: a read model that is kept up to date by the events of `order`,
so reading it costs the orders nothing.

## Endpoints

All under `/v1`; errors are RFC 9457 problems. `RegisterRoutes(staff)` puts them on `staff`, which
`internal/app` puts behind `auth.Authenticate` and the `staff` role.

| Method | Path | Success | Errors |
|---|---|---|---|
| GET | `/reports/sales` | 200, the period's `days` and `totals`, each with `orders`, `revenue`, `refunds` and `net` | 400 `invalid_query` |

Every endpoint also answers 401 `unauthenticated`, 403 `forbidden` and 429 `rate_limited`.

`from` and `to` are dates, such as `2026-12-01`, and both belong to the period. Without `to` it ends today,
without `from` it has 30 days. A period of more than 366 days, or one that ends before it starts, is
`invalid_query`.

## Rules

- A paid order counts on the day it was paid, with its `total`. A refund counts on the day the money went
  back, whenever its order was paid, so a day's `net` can be negative.
- Only the refund of a paid order counts. A payment that came after its order was cancelled never was a sale,
  so neither it nor its refund is in the report.
- A day is one in UTC, by the time in the event and not by when it is handled. A day without a sale or a
  refund is left out.
- Amounts are in the minor unit of their currency. Each currency has days and a total of its own, since
  `CATALOG_CURRENCY` may change and amounts in two currencies cannot be added up.
- An event counts once, however often it is delivered: `report_inbox` remembers it in the transaction that
  adds it.
- The report is a moment behind the orders.
- In a store that sold before it had this module, the report starts with the events that `events.order` still
  holds, `STREAM_MAX_LEN` or a little more. Older sales are not in it.

## Events

Read from the order module's stream `events.order` in the consumer group `report` (`Consumer()`). An event of
another type is passed over; one that fails is tried again, and after `STREAM_MAX_DELIVERIES` times moved to
the dead letter stream `events.order.dead`.

| Type | Effect |
|---|---|
| `order.paid` | Its day has one more order, and its `total` as revenue |
| `order.refunded` | Its day has its `amount` as refunds |

## Schema

`sales_daily`: `day` and `currency` (together the primary key), `orders`, `revenue`, `refunds`. Each addition
is one statement that adds to the row, so events handled at the same moment all count.

`report_inbox`, the events handled, with the layout `internal/platform/inbox` asks for.

## Public API

`(*Module).Consumer()` returns the component that handles the events; `internal/app` runs it. No other module
calls this one.

## Dependencies

None it calls. Of `order` it knows only the events.

## Reading order

1. `domain/`: `sales.go`, `period.go`, then `errors.go`.
2. `usecase/ports.go`, `report.go`, then `record_sale.go`, `record_refund.go` and `sales.go`.
3. `gateway/postgres/`: `sales_repo.go`, `sales_add.go` and `sales_between.go`.
4. `transport/event/` and `transport/rest/`.
5. `module.go`.
