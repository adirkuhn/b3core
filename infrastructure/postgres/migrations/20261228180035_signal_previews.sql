-- +goose Up
-- A preview tells an early breakout of the RSI that the session makes at the
-- price of now of the Profit of a user, before its close. It is kept once a
-- day per share and direction by notifications_once, like the other kinds.
ALTER TABLE notifications
    DROP CONSTRAINT notifications_kind_check,
    ADD CONSTRAINT notifications_kind_check CHECK (
        kind IN ('detected', 'confirmed') AND setup IS NOT NULL AND direction IS NOT NULL AND mark IS NULL AND structure IS NULL
            AND trade_id IS NULL
        OR kind = 'previewed' AND setup IS NOT NULL AND direction IS NOT NULL AND level IS NOT NULL AND price IS NOT NULL
            AND source IS NOT NULL AND quoted_at IS NOT NULL AND mark IS NULL AND structure IS NULL AND trade_id IS NULL
        OR kind = 'level_reached' AND mark IS NOT NULL AND level IS NOT NULL AND price IS NOT NULL AND setup IS NULL
            AND structure IS NULL AND trade_id IS NULL
        OR kind IN ('idea_new', 'entry_reached') AND structure IS NOT NULL AND cost IS NOT NULL AND expiry IS NOT NULL
            AND (kind = 'idea_new' OR level IS NOT NULL) AND setup IS NULL AND mark IS NULL AND trade_id IS NULL
        OR kind IN ('stop_reached', 'target_reached', 'manage_point') AND trade_id IS NOT NULL AND structure IS NOT NULL
            AND level IS NOT NULL AND price IS NOT NULL AND setup IS NULL AND mark IS NULL
        OR kind = 'roll_due' AND trade_id IS NOT NULL AND structure IS NOT NULL AND leg IS NOT NULL AND quantity IS NOT NULL
            AND level IS NOT NULL AND price IS NOT NULL AND expiry IS NOT NULL AND setup IS NULL AND mark IS NULL
        OR kind = 'mesh_step' AND trade_id IS NOT NULL AND structure IS NOT NULL AND direction IS NOT NULL
            AND level IS NOT NULL AND price IS NOT NULL AND setup IS NULL AND mark IS NULL);

-- +goose Down
DELETE FROM notifications WHERE kind = 'previewed';
ALTER TABLE notifications
    DROP CONSTRAINT notifications_kind_check,
    ADD CONSTRAINT notifications_kind_check CHECK (
        kind IN ('detected', 'confirmed') AND setup IS NOT NULL AND direction IS NOT NULL AND mark IS NULL AND structure IS NULL
            AND trade_id IS NULL
        OR kind = 'level_reached' AND mark IS NOT NULL AND level IS NOT NULL AND price IS NOT NULL AND setup IS NULL
            AND structure IS NULL AND trade_id IS NULL
        OR kind IN ('idea_new', 'entry_reached') AND structure IS NOT NULL AND cost IS NOT NULL AND expiry IS NOT NULL
            AND (kind = 'idea_new' OR level IS NOT NULL) AND setup IS NULL AND mark IS NULL AND trade_id IS NULL
        OR kind IN ('stop_reached', 'target_reached', 'manage_point') AND trade_id IS NOT NULL AND structure IS NOT NULL
            AND level IS NOT NULL AND price IS NOT NULL AND setup IS NULL AND mark IS NULL
        OR kind = 'roll_due' AND trade_id IS NOT NULL AND structure IS NOT NULL AND leg IS NOT NULL AND quantity IS NOT NULL
            AND level IS NOT NULL AND price IS NOT NULL AND expiry IS NOT NULL AND setup IS NULL AND mark IS NULL
        OR kind = 'mesh_step' AND trade_id IS NOT NULL AND structure IS NOT NULL AND direction IS NOT NULL
            AND level IS NOT NULL AND price IS NOT NULL AND setup IS NULL AND mark IS NULL);
