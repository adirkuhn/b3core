-- The shares a user has open in the page, which the collector of the user
-- follows every few seconds with their chain, and how long each quote of
-- Profit stays fresh: a weekly seen once a round stays fresh for the round.
-- The focus is the presence of an open page; it records no event.

-- +goose Up
ALTER TABLE realtime_quotes ADD COLUMN fresh_for integer CHECK (fresh_for BETWEEN 60 AND 1200);
ALTER TABLE realtime_quote_minutes ADD COLUMN fresh_for integer CHECK (fresh_for BETWEEN 60 AND 1200);

CREATE TABLE realtime_focus (
    tenant_id uuid NOT NULL,
    user_id   uuid NOT NULL,
    ticker    text NOT NULL CHECK (ticker ~ '^[A-Z][A-Z0-9]{3}[0-9]{1,2}$'),
    until     timestamptz NOT NULL,
    PRIMARY KEY (tenant_id, user_id, ticker),
    FOREIGN KEY (tenant_id, user_id) REFERENCES users (tenant_id, id) ON DELETE CASCADE
);

ALTER TABLE realtime_focus ENABLE ROW LEVEL SECURITY;
ALTER TABLE realtime_focus FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON realtime_focus TO b3core_app
    USING (tenant_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant', true), '')::uuid);
GRANT SELECT, INSERT, UPDATE, DELETE ON realtime_focus TO b3core_app;

-- +goose Down
DROP TABLE realtime_focus;
ALTER TABLE realtime_quote_minutes DROP COLUMN fresh_for;
ALTER TABLE realtime_quotes DROP COLUMN fresh_for;
