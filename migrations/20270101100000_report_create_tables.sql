-- +goose Up
CREATE TABLE sales_daily (
    day      date    NOT NULL,
    currency text    NOT NULL,
    orders   integer NOT NULL,
    revenue  bigint  NOT NULL,
    refunds  bigint  NOT NULL,
    PRIMARY KEY (day, currency)
);

CREATE TABLE report_inbox (
    consumer text,
    event_id uuid,
    seen_at  timestamptz NOT NULL,
    PRIMARY KEY (consumer, event_id)
);

-- +goose Down
DROP TABLE report_inbox;
DROP TABLE sales_daily;
