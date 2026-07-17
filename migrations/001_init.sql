-- Orders table: holds the CURRENT (latest) state of every order.
-- We do not store a full event log here — only the latest snapshot,
-- because that's what the List Orders API needs to serve.

CREATE TABLE IF NOT EXISTS orders (
    order_id      TEXT PRIMARY KEY,
    customer_id   TEXT NOT NULL DEFAULT '',
    restaurant_id TEXT NOT NULL DEFAULT '',
    items         JSONB NOT NULL DEFAULT '[]',
    status        TEXT NOT NULL DEFAULT 'Received',

    -- The event timestamp of the LAST event we successfully applied
    -- to the *core fields* (create + item updates). Used for
    -- last-write-wins conflict resolution, NOT for the status field.
    last_core_event_ts   TIMESTAMPTZ NOT NULL DEFAULT 'epoch',

    -- Separately tracked for status, because status updates and
    -- item updates are independent streams of events and should not
    -- clobber each other's "latest" comparison.
    last_status_event_ts TIMESTAMPTZ NOT NULL DEFAULT 'epoch',

    -- True once an order.create event has actually been applied.
    -- Lets us tell "real order" apart from a "placeholder" row that
    -- only exists because an update arrived before the create did.
    is_created    BOOLEAN NOT NULL DEFAULT FALSE,

    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_orders_status ON orders(status);
CREATE INDEX IF NOT EXISTS idx_orders_updated_at ON orders(updated_at DESC);

-- Dedup table: records every event_id we've fully processed.
-- Guarantees exact-duplicate / replayed events are a true no-op,
-- independent of the last-write-wins timestamp logic above.
CREATE TABLE IF NOT EXISTS processed_events (
    event_id     TEXT PRIMARY KEY,
    processed_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
