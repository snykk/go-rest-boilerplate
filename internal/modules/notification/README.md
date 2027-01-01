# Module: notification

The emails that tell customers what happened to their orders. It has no endpoints and no settings: it reacts
to the events of `order`, and sends through the mail server of the `MAIL_*` settings.

## Emails

Each is plain text with an HTML version, written from the templates in `gateway/mail/templates/`.

| Kind | Sent when | Says |
|---|---|---|
| `notification.order_confirmation` | An order is paid | The products by name with what they cost, the subtotal, the discount, if any, and the total |
| `notification.order_shipment` | Staff ship a paid order | How to follow the shipment: its tracking |
| `notification.order_delivery` | A shipped order is delivered | The products by name, and that they can be reviewed |
| `notification.order_refund` | A paid order was cancelled and its money went back | How much went back |
| `notification.order_cancellation` | An order is cancelled before it is paid | Which order it was, and why: it was not paid in time, the customer asked for it, or staff did it |

## Rules

- An event is recorded in the inbox only after the mail server took its email. Recording has 5 seconds of its
  own, so an email that used up the time of its event is recorded as well. When the process dies or the
  database fails between the two, the event is delivered again and the customer gets the email twice. That is
  accepted here: an email that comes twice does less harm than one that never comes.
- An email that cannot be sent fails its event, which is tried again, so it is not lost while the mail server
  is down for a moment. The account module's codes go through the mailer's queue instead, where a request does
  not wait for them and a failure is only logged.
- `MAIL_TIMEOUT` bounds a send, and `STREAM_HANDLER_TIMEOUT` the event as a whole.
- An event of an account that does not exist is logged at WARN and done with.
- Product names are those of the catalog now. A product the store stopped selling since is called "A product
  no longer sold".
- Neither a log record nor an error names a customer or an address. The events do not carry them either, so
  the module asks `account` for them.

## Events

Read from the order module's stream `events.order` in the consumer group `notification` (`Consumer()`, which
`internal/app` runs). An event of another type is passed over; one that fails is tried again, and after
`STREAM_MAX_DELIVERIES` times moved to the dead letter stream `events.order.dead`.

| Type | Effect |
|---|---|
| `order.paid` | The customer gets the confirmation |
| `order.cancelled` | The customer gets the cancellation |
| `order.shipped` | The customer gets the tracking |
| `order.delivered` | The customer gets the list of what was delivered |
| `order.refunded` | The customer hears how much went back |

## Schema

`notification_inbox`, the events whose emails were sent, with the layout `internal/platform/inbox` asks for.

## Dependencies

- `account`, asked through `gateway/account/` for a customer's name and email address.
- `catalog`, asked through `gateway/catalog/` for the names of products.

No module calls this one.

## Reading order

1. `domain/`: `order.go` and `customer.go`, what an email says and to whom.
2. `usecase/ports.go`, `notification.go`, whose `once` keeps an event to one email, then
   `send_order_confirmation.go`.
3. `gateway/mail/mail.go` and its templates, then `gateway/postgres/inbox.go`.
4. `transport/event/`: `consumer.go`, then `order_paid.go`.
5. `module.go`.
