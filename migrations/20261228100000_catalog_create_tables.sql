-- +goose Up
CREATE TABLE categories (
    id        uuid PRIMARY KEY,
    name      text NOT NULL,
    parent_id uuid REFERENCES categories (id)
);
CREATE UNIQUE INDEX categories_name_key ON categories (parent_id, lower(name)) NULLS NOT DISTINCT;

CREATE TABLE products (
    id          uuid        PRIMARY KEY,
    sku         text        NOT NULL,
    name        text        NOT NULL,
    description text        NOT NULL,
    category_id uuid        NOT NULL REFERENCES categories (id),
    price       bigint      NOT NULL CHECK (price > 0),
    active      boolean     NOT NULL,
    created_at  timestamptz NOT NULL,
    updated_at  timestamptz NOT NULL
);
CREATE UNIQUE INDEX products_sku_key ON products (sku);
CREATE INDEX products_category_id_idx ON products (category_id, created_at DESC, id DESC) WHERE active;

-- +goose Down
DROP TABLE products;
DROP TABLE categories;
