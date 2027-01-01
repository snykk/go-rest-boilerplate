-- +goose Up
CREATE TABLE stock_alerts (
    product_id   uuid,
    account_id   uuid,
    created_at   timestamptz NOT NULL,
    available_at timestamptz,
    send_at      timestamptz,
    PRIMARY KEY (product_id, account_id)
);
CREATE INDEX stock_alerts_send_at_idx ON stock_alerts (send_at) WHERE send_at IS NOT NULL;

-- +goose Down
DROP TABLE stock_alerts;
