-- +goose Up
CREATE TABLE dead_letters (
    id          uuid PRIMARY KEY,
    event_id    uuid NOT NULL,
    tenant_id   uuid NOT NULL,
    source      text NOT NULL CHECK (source IN ('relay', 'consumer')),
    consumer    text CHECK (length(consumer) BETWEEN 1 AND 100),
    reason      text NOT NULL,
    attempts    integer NOT NULL CHECK (attempts > 0),
    status      text NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'retried', 'archived')),
    created_at  timestamptz NOT NULL DEFAULT now(),
    resolved_at timestamptz,
    FOREIGN KEY (tenant_id, event_id) REFERENCES domain_events (tenant_id, event_id),
    CHECK ((source = 'consumer') = (consumer IS NOT NULL)),
    CHECK ((status = 'open') = (resolved_at IS NULL))
);

-- Recording the same failure twice must not create a second open entry.
CREATE UNIQUE INDEX dead_letters_open_idx ON dead_letters (event_id, source, consumer)
    NULLS NOT DISTINCT WHERE status = 'open';

ALTER TABLE dead_letters ENABLE ROW LEVEL SECURITY;
ALTER TABLE dead_letters FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON dead_letters TO b3core_app
    USING (tenant_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid);

CREATE POLICY relay_read ON dead_letters FOR SELECT TO b3core_relay USING (true);
CREATE POLICY relay_insert ON dead_letters FOR INSERT TO b3core_relay WITH CHECK (true);

GRANT SELECT, INSERT, UPDATE (status, resolved_at) ON dead_letters TO b3core_app;
GRANT SELECT, INSERT ON dead_letters TO b3core_relay;

-- +goose Down
DROP TABLE dead_letters;
