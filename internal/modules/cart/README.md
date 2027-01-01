# Module: cart

What each customer means to order: one cart per account, filled product by product and priced from the catalog
whenever it is read.

## Endpoints

All under `/v1`; errors are RFC 9457 problems. `RegisterRoutes(customer)` puts them on `customer`, which
`internal/app` puts behind `auth.Authenticate` and the `customer` role. Each acts on the cart of the account
the access token names.

| Method | Path | Success | Errors |
|---|---|---|---|
| GET | `/cart` | 200, the cart at the catalog's prices now | |
| PUT | `/cart/items/{product_id}` | 200, the cart with the product's `quantity` set; 0 removes it | 400 `malformed_json`, 404 `not_found`, 409 `cart_full`, 413 `body_too_large`, 422 `validation_failed` |
| DELETE | `/cart` | 204, the cart is empty | |

Every endpoint also answers 401 `unauthenticated`, 403 `forbidden` and 429 `rate_limited`. A `{product_id}`
that is not a UUID answers 404 without reaching the database.

## Settings

Read by `config.go`; the application reports an invalid value at start-up.

| Variable | Default | Notes |
|---|---|---|
| `CART_TTL` | `720h` | How long a cart is kept after its last change |

## Rules

- A cart holds at most 50 products, each with a `quantity` of 1 to 99, in the order they were added.
- The cart stores no price: `GET` asks the catalog, so a price the staff change shows on the next read, and
  the checkout prices again.
- Only a product the store sells can be added. One deactivated later stays in the cart with `available: false`
  and no price, and counts for nothing in the `subtotal`, until the customer removes it or it is sold again.
- `available` says nothing of stock: whether units are left is for `inventory` to say, and an order that asks
  for more than there are is refused at checkout.
- A placed order takes its units out of the cart, once however often its event is delivered. What the customer
  added meanwhile stays.
- The job `cart.cleanup` (`Jobs()`) removes every hour the carts nobody changed for `CART_TTL`, 1000 at most
  each time and the oldest first. One that its customer is changing at that moment is passed over. Reading a
  cart does not keep it.

## Events

Read from the order module's stream `events.order` in the consumer group `cart` (`Consumer()`). An event of another type is passed over; one that fails is tried again, and after
`STREAM_MAX_DELIVERIES` times moved to the dead letter stream `events.order.dead`.

| Type | Effect |
|---|---|
| `order.placed` | The ordered units leave the cart of the order's account |

## Schema

`carts`, a row per account that ever used one: `account_id` (primary key), `updated_at`. `cart_items`:
`account_id`, `product_id` (together the primary key), `quantity`, `added_at`; they go with their cart. The index `carts_updated_at_idx` serves the cleanup.

`cart_inbox`, the events handled, with the layout `internal/platform/inbox` asks for.

Every change locks the cart's row first, so changes to one cart apply one after the other.

## Public API

- `contract/`: `Item` (product ID, quantity). Standard library only.
- `api.go`: `(*Module).API()` returns `API`, whose `Items(ctx, accountID)` returns what the account's cart
  holds, sold or not.
- `(*Module).Jobs()` returns the scheduled job and `(*Module).Consumer()` the component that handles the events;
  `internal/app` runs them.

## Dependencies

`catalog`, asked through `gateway/catalog/` for the products the store sells and their prices.

## Reading order

1. `domain/`: `cart.go`, then `errors.go`.
2. `usecase/ports.go`, `cart.go`, then `set_item.go`, `remove_ordered.go` and
   `remove_stale_carts.go`.
3. `gateway/catalog/products.go`, and `gateway/postgres/`: `cart_repo.go`, then `cart_update.go` and
   `cart_remove_stale.go`.
4. `transport/rest/`, `transport/cron/` and `transport/event/`.
5. `contract/contract.go` and `api.go`: what other modules see.
6. `module.go`.
