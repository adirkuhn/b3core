-- +goose Up
CREATE TABLE outbox (
    event_id        uuid PRIMARY KEY,
    tenant_id       uuid NOT NULL,
    status          text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'published', 'dead')),
    attempts        integer NOT NULL DEFAULT 0 CHECK (attempts >= 0),
    next_attempt_at timestamptz NOT NULL DEFAULT now(),
    published_at    timestamptz,
    last_error      text,
    FOREIGN KEY (tenant_id, event_id) REFERENCES domain_events (tenant_id, event_id),
    CHECK ((status = 'published') = (published_at IS NOT NULL))
);

CREATE INDEX outbox_pending_idx ON outbox (next_attempt_at) WHERE status = 'pending';

ALTER TABLE outbox ENABLE ROW LEVEL SECURITY;
ALTER TABLE outbox FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON outbox TO b3core_app
    USING (tenant_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid);

CREATE POLICY relay_read ON outbox FOR SELECT TO b3core_relay USING (true);
CREATE POLICY relay_update ON outbox FOR UPDATE TO b3core_relay USING (true);

-- The app can only enqueue. Delivery state belongs to the relay.
GRANT INSERT (event_id, tenant_id) ON outbox TO b3core_app;
GRANT SELECT, UPDATE (status, attempts, next_attempt_at, published_at, last_error) ON outbox TO b3core_relay;

-- +goose Down
DROP TABLE outbox;
