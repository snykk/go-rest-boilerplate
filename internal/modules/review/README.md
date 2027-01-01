# Module: review

What customers say about the products they received: a rating and a text, once per product.

## Endpoints

All under `/v1`; errors are RFC 9457 problems. `RegisterRoutes(read, write)` puts them on two groups: `read`
is open to anyone, and `internal/app` puts `write` behind `auth.Authenticate` and the `customer` role.

| Group | Method | Path | Success | Errors |
|---|---|---|---|---|
| read | GET | `/products/{id}/reviews` | 200, a page of the product's reviews, newest first | 400 `invalid_query`, 404 `not_found` |
| write | POST | `/products/{id}/reviews` | 201, the review | 400 `malformed_json`, 403 `review_not_allowed`, 404 `not_found`, 409 `review_exists`, 413 `body_too_large`, 422 `validation_failed` |

Every endpoint also answers 429 `rate_limited`, and those on `write` 401 `unauthenticated` and 403
`forbidden`. `GET` takes `limit` and `offset`. An `{id}` that is not a UUID answers 404 without reaching the
database.

## Settings

Read by `config.go`; the application reports an invalid value at start-up.

| Variable | Default | Notes |
|---|---|---|
| `REVIEW_DEFAULT_PAGE_SIZE` | `20` | Reviews in a list that asks for no `limit` |
| `REVIEW_MAX_PAGE_SIZE` | `100` | The most reviews a list returns; a larger `limit` is lowered to it |

## Rules

- A review has a `rating` of 1 to 5 and a `body` of 1 to 2000 characters, without the spaces around it.
- Only a customer who received the product can review it: one of their orders with it must be `delivered`. Any
  other review is `review_not_allowed`.
- A customer reviews a product once. A second review is `review_exists`, also when both are sent at once.
- A review is never changed, removed or moderated.
- It shows the name its author's account had when it was written, and never the account's ID.
- A product that is no longer sold keeps its reviews, and who received it can still review it.

## Schema

`reviews`: `id` (UUIDv7), `product_id` and `account_id` (together unique), `author`, `rating`, `body`,
`created_at`. The index `reviews_product_id_created_at_idx` serves the list.

## Dependencies

Each is asked through its `API` by a gateway of the same name under `gateway/`:

- `catalog`: whether a product exists;
- `order`: whether the customer received it;
- `account`: what the author is called.

Reviews are not part of `catalog` because of the second: `order` asks `catalog` for prices, so `catalog` must
never ask `order`.

## Reading order

1. `domain/`: `review.go`, then `errors.go`.
2. `usecase/ports.go`, `review.go`, then `create_review.go` and `list_reviews.go`.
3. `gateway/order/orders.go`, for one of the three modules it asks, and `gateway/postgres/`: `review_repo.go`,
   `review_create.go` and `review_list.go`.
4. `transport/rest/`.
5. `module.go`.
