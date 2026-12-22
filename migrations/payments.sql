CREATE TABLE accounts (
    user_id bigint PRIMARY KEY CHECK (user_id > 0),
    balance bigint NOT NULL DEFAULT 0 CHECK (balance >= 0)
);
CREATE TABLE inbox (
    event_id uuid PRIMARY KEY,
    order_id uuid NOT NULL,
    user_id bigint NOT NULL CHECK (user_id > 0),
    amount bigint NOT NULL CHECK (amount > 0),
    received_at timestamptz NOT NULL DEFAULT now(),
    processed_at timestamptz
);
CREATE INDEX inbox_pending ON inbox(received_at) WHERE processed_at IS NULL;
CREATE TABLE payments (
    order_id uuid PRIMARY KEY,
    user_id bigint NOT NULL,
    amount bigint NOT NULL CHECK (amount > 0),
    success boolean NOT NULL DEFAULT false,
    reason text,
    created_at timestamptz NOT NULL DEFAULT now()
);
