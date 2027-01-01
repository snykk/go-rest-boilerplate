-- +goose Up
CREATE TABLE reviews (
    id         uuid        PRIMARY KEY,
    product_id uuid        NOT NULL,
    account_id uuid        NOT NULL,
    author     text        NOT NULL,
    rating     smallint    NOT NULL,
    body       text        NOT NULL,
    created_at timestamptz NOT NULL,
    CONSTRAINT reviews_product_id_account_id_key UNIQUE (product_id, account_id)
);
CREATE INDEX reviews_product_id_created_at_idx ON reviews (product_id, created_at DESC, id DESC);

-- +goose Down
DROP TABLE reviews;
