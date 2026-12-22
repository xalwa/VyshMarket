CREATE TABLE orders (
    id uuid PRIMARY KEY,
    user_id bigint NOT NULL CHECK (user_id > 0),
    amount bigint NOT NULL CHECK (amount > 0),
    description text NOT NULL,
    status text NOT NULL DEFAULT 'NEW' CHECK (status IN ('NEW','FINISHED','CANCELLED')),
    reason text,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX orders_by_user ON orders(user_id, created_at DESC);
