-- +goose Up
CREATE TABLE processed_events (
    consumer     text NOT NULL CHECK (length(consumer) BETWEEN 1 AND 100),
    event_id     uuid NOT NULL,
    tenant_id    uuid NOT NULL,
    processed_at timestamptz NOT NULL DEFAULT now(),
    -- Several consumers may handle the same event, each of them once.
    PRIMARY KEY (consumer, event_id),
    FOREIGN KEY (tenant_id, event_id) REFERENCES domain_events (tenant_id, event_id)
);

ALTER TABLE processed_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE processed_events FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON processed_events TO b3core_app
    USING (tenant_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid);

GRANT SELECT, INSERT ON processed_events TO b3core_app;

-- +goose Down
DROP TABLE processed_events;
