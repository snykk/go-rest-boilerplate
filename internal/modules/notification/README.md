# Module: notification

The emails that tell customers what happened to their orders, and that a product they wait for is back in
stock. It reacts to the events of `order` and `inventory`, and sends through the mail server of the `MAIL_*`
settings. It has no settings of its own.

## Endpoints

All under `/v1`; errors are RFC 9457 problems. `RegisterRoutes(customer)` puts them on a group that
`internal/app` puts behind `auth.Authenticate` and the `customer` role.

| Method | Path | Success | Errors |
|---|---|---|---|
| POST | `/products/{id}/stock-alert` | 204: the caller is emailed the next time the product is back in stock | 404 `not_found` |
| DELETE | `/products/{id}/stock-alert` | 204: the caller no longer waits for it | 404 `not_found` |

Every endpoint also answers 401 `unauthenticated`, 403 `forbidden` and 429 `rate_limited`. An `{id}` that is
not a UUID answers 404 without reaching the database.

## Emails

Each is plain text with an HTML version, written from the templates in `gateway/mail/templates/`.

| Kind | Sent when | Says |
|---|---|---|
| `notification.order_confirmation` | An order is paid | The products by name with what they cost, the subtotal, the discount, if any, and the total |
| `notification.order_shipment` | Staff ship a paid order | How to follow the shipment: its tracking |
| `notification.order_delivery` | A shipped order is delivered | The products by name, and that they can be reviewed |
| `notification.order_refund` | A paid order was cancelled and its money went back | How much went back |
| `notification.order_cancellation` | An order is cancelled before it is paid | Which order it was, and why: it was not paid in time, the customer asked for it, or staff did it |
| `notification.back_in_stock` | A product the customer waits for is available again | The product by name, and that no other email follows |

## Rules

About orders:

- An event is recorded in the inbox only after the mail server took its email. Recording has 5 seconds of its
  own, so an email that used up the time of its event is recorded as well. When the process dies or the
  database fails between the two, the event is delivered again and the customer gets the email twice. That is
  accepted here: an email that comes twice does less harm than one that never comes.
- An email that cannot be sent fails its event, which is tried again, so it is not lost while the mail server
  is down for a moment. The account module's codes go through the mailer's queue instead, where a request does
  not wait for them and a failure is only logged.
- `MAIL_TIMEOUT` bounds a send, and `STREAM_HANDLER_TIMEOUT` the event as a whole.
- An event of an account that does not exist is logged at WARN and done with.

About products that are back in stock:

- An account has one alert for a product at most: asking again changes nothing, and neither does removing what
  is not there. Only a product the store sells now can be asked for, also while it is in stock; the email then
  comes the next time it was sold out and returns.
- `stock.available` makes the alerts due that were set before it, in one statement, and sends nothing. The job
  `notification.stock-alerts` sends them: every minute, 100 at most, the longest due first.
- The emails do not go out inside the consumer, because one event may have any number of them. A handler has
  `STREAM_HANDLER_TIMEOUT` for all its work, and an event that fails `STREAM_MAX_DELIVERIES` times is a dead
  letter, so a long list would end half sent and one bad address would hold up everyone after it.
- An alert is claimed for 5 minutes before its email is sent and removed after, so an email that fails is
  tried again alone. Removing it has 5 seconds of its own as well, and when the process dies or the database
  fails before, the customer gets the email twice, as above.
- After 24 hours an alert that could not be sent is removed and logged at WARN as `stock alert dropped`: by
  then it is no news. One of an account that does not exist, or of a product no longer sold, is removed too.

About both:

- Product names are those of the catalog now. A product the store stopped selling since is called "A product
  no longer sold".
- Neither a log record nor an error names a customer or an address. The events do not carry them either, so
  the module asks `account` for them.

## Events

Read from the streams `events.order` of the order module and `events.inventory` of the inventory module, each
in the consumer group `notification` (`Consumers()`, which `internal/app` runs). An event of another type is
passed over; one that fails is tried again, and after `STREAM_MAX_DELIVERIES` times moved to the dead letter
stream, `events.order.dead` or `events.inventory.dead`.

| Type | Effect |
|---|---|
| `order.paid` | The customer gets the confirmation |
| `order.cancelled` | The customer gets the cancellation |
| `order.shipped` | The customer gets the tracking |
| `order.delivered` | The customer gets the list of what was delivered |
| `order.refunded` | The customer hears how much went back |
| `stock.available` | The alerts of the customers who wait for the product are due |

## Schema

`notification_inbox`, the events about orders whose emails were sent, with the layout
`internal/platform/inbox` asks for. `stock.available` needs none: handled again, it finds no alert to change.

`stock_alerts`, a row per account and product that waits: `product_id` and `account_id` (together the primary
key), `created_at`, `available_at`, when the product became available, and `send_at`, when the alert is tried
next. The last two are null until the alert is due; the partial index `stock_alerts_send_at_idx` serves the
job.

## Dependencies

- `account`, asked through `gateway/account/` for a customer's name and email address.
- `catalog`, asked through `gateway/catalog/` for the names of products and whether they are sold.

No module calls this one.

## Reading order

1. `domain/`: `order.go`, `customer.go` and `alert.go`, what an email says and to whom.
2. `usecase/ports.go`, `notification.go`, whose `once` keeps an event to one email, then
   `send_order_confirmation.go`. For products: `subscribe.go`, `mark_alerts_due.go`, `send_stock_alerts.go`.
3. `gateway/mail/mail.go` and its templates, then `gateway/postgres/`: `inbox.go` and `alert_claim.go`.
4. `transport/event/`: `consumer.go`, then `order_paid.go` and `stock_consumer.go`.
5. `transport/cron/` and `transport/rest/`.
6. `module.go`.
