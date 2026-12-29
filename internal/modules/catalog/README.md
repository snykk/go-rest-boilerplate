# Module: catalog

The products of the store and the categories that group them. Staff manage both; everyone reads them, the
busiest reads from a cache in Redis.

## Endpoints

All under `/v1`; errors are RFC 9457 problems. `RegisterRoutes(read, write)` puts the reads on `read` and the
changes on `write`, which `internal/app` puts behind `auth.Authenticate` and the `staff` role, so every
`write` endpoint also answers 401 `unauthenticated` and 403 `forbidden`.

| Group | Method | Path | Success | Errors |
|---|---|---|---|---|
| read | GET | `/products` | 200, a page of active products | 400 `invalid_query` |
| read | GET | `/products/{id}` | 200, an active product | 404 `not_found` |
| read | GET | `/categories` | 200, the category tree, ordered by name | |
| write | POST | `/products` | 201, the product, active | 409 `sku_taken`, 422 `validation_failed` |
| write | PUT | `/products/{id}` | 200, the product with every part replaced | 404 `not_found`, 409 `sku_taken`, 422 `validation_failed` |
| write | DELETE | `/products/{id}` | 204, the product is deactivated | 404 `not_found` |
| write | POST | `/categories` | 201, the category | 409 `category_name_taken`, 422 `validation_failed` |
| write | PUT | `/categories/{id}` | 200, the category with its name and parent replaced | 404 `not_found`, 409 `category_name_taken`, 422 `validation_failed` |
| write | DELETE | `/categories/{id}` | 204 | 404 `not_found`, 409 `category_not_empty` |

`GET /products` takes `category`, `min_price`, `max_price`, `q` (part of the name, in any case), `sort`
(`newest`, the default, `name` or `price`), `limit` and `offset`. Every endpoint with a body also answers 400
`malformed_json` and 413 `body_too_large`, and every endpoint 429 `rate_limited`. An `{id}` that is not a UUID
answers 404 without reaching the database.

## Settings

Read by `config.go`; the application reports an invalid value at start-up.

| Variable | Default | Notes |
|---|---|---|
| `CATALOG_CURRENCY` | `USD` | The store's one currency, an ISO 4217 code of three capital letters |
| `CATALOG_CACHE_TTL` | `60s` | How long a cached product or first page lives; at least `1ms` |
| `CATALOG_DEFAULT_PAGE_SIZE` | `20` | Products in a list that asks for no `limit` |
| `CATALOG_MAX_PAGE_SIZE` | `100` | The most products a list returns; a larger `limit` is lowered to it |

## Rules

- `price` is a whole number from 1 to 1,000,000,000,000 in the minor unit of the currency: 1250 is $12.50.
  No product carries a currency of its own, so changing `CATALOG_CURRENCY` relabels every price and converts
  none.
- `sku`: 1 to 64 characters of `A-Z`, `0-9` and `-`, unique among all products, active or not.
- `name`: trimmed, 1 to 200 characters on one line. `description`: trimmed, at most 5000 characters.
- A product is deactivated, never deleted, so an order can always name it. A deactivated product is neither
  listed nor returned, and `PUT` with `"active": true` brings it back; without `active`, `PUT` leaves it as it
  is.
- The category tree has one level under the top: a category with a parent takes no children, and one with
  children takes no parent. Names are unique under one parent, in any case. The writes that shape the tree
  take one lock on the table, so two of them at once cannot build a second level.
- A category is deleted only when it holds no product, active or not, and no child.
- The `category` filter matches the products of exactly that category, not of the ones under it.

## The cache

`gateway/cache.ProductRepo` wraps the Postgres repository, behind the same port. It keeps one product by ID
(`catalog:product:<id>`) and the first page of a category in the default order and size
(`catalog:category:<id>`), each for `CATALOG_CACHE_TTL`. A write removes the entries it makes old once it has
committed, so the next read sees it. A read that is loading while a write commits can still store the old
value after that; it lasts at most the time to live. Prices that count, those of `API.Products`, never come
from the cache.

Each Redis call gets 200 ms. When Redis fails, Postgres serves the call and the record `catalog cache failed`
says so at WARN.

## Tables

`categories`:

| Column | Type | Notes |
|---|---|---|
| `id` | `uuid` | primary key, UUIDv7 |
| `name` | `text` | unique index `categories_name_key` on the parent and the lower-cased name |
| `parent_id` | `uuid` | null at the top of the tree |

`products`:

| Column | Type | Notes |
|---|---|---|
| `id` | `uuid` | primary key, UUIDv7 |
| `sku` | `text` | unique index `products_sku_key` |
| `name`, `description` | `text` | |
| `category_id` | `uuid` | references `categories` |
| `price` | `bigint` | minor unit |
| `active` | `boolean` | |
| `created_at`, `updated_at` | `timestamptz` | |

The partial index `products_category_id_idx` serves the list of a category, newest first.

## Public API

- `contract/`: `Product` (ID, SKU, name, price, currency). Standard library only.
- `api.go`: `(*Module).API()` returns `API`. `Products(ctx, ids)` returns the active products among the IDs by
  ID, read from Postgres; `Exists(ctx, id)` reports whether a product, active or not, has the ID.

## Dependencies

No other module.

## Reading order

1. `domain/`: `product.go`, `category.go`, then `errors.go`.
2. `usecase/ports.go`, `product.go`, then one use case, such as `update_product.go`.
3. `gateway/postgres/`: `product_repo.go`, `product_row.go`, then one method, such as `product_list.go`; then
   `gateway/cache/product_repo.go`.
4. `transport/rest/`: `routes.go`, `handler.go`, then one endpoint, such as `list_products.go`, and
   `errors.go`.
5. `contract/contract.go` and `api.go`: what other modules see.
6. `config.go`, then `module.go`.
