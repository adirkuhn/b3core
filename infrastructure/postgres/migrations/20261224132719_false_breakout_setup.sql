-- The scan also stores false breakouts, and the watchlist tells them.

-- +goose Up
ALTER TABLE chart_signals
    DROP CONSTRAINT chart_signals_setup_check,
    ADD CONSTRAINT chart_signals_setup_check
        CHECK (setup IN ('bollinger_reentry', 'rsi_early_breakout', 'rsi_divergence', 'false_breakout'));
ALTER TABLE notifications
    DROP CONSTRAINT notifications_setup_check,
    ADD CONSTRAINT notifications_setup_check
        CHECK (setup IN ('bollinger_reentry', 'rsi_early_breakout', 'rsi_divergence', 'false_breakout'));

-- +goose Down
DELETE FROM notifications WHERE setup = 'false_breakout';
DELETE FROM chart_signals WHERE setup = 'false_breakout';
ALTER TABLE notifications
    DROP CONSTRAINT notifications_setup_check,
    ADD CONSTRAINT notifications_setup_check CHECK (setup IN ('bollinger_reentry', 'rsi_early_breakout', 'rsi_divergence'));
ALTER TABLE chart_signals
    DROP CONSTRAINT chart_signals_setup_check,
    ADD CONSTRAINT chart_signals_setup_check CHECK (setup IN ('bollinger_reentry', 'rsi_early_breakout', 'rsi_divergence'));
