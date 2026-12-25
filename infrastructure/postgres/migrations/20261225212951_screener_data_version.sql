-- The screener keeps the market in memory and reads it again when the data
-- changes. It needs to know when the CVM was last imported: only the time is
-- granted, not the names or stamps of the archives.

-- +goose Up
GRANT SELECT (imported_at) ON cvm_archives TO b3core_app;

-- +goose Down
REVOKE SELECT (imported_at) ON cvm_archives FROM b3core_app;
