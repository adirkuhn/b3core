-- When the CVM first received the statements of each period of a company:
-- the day its results were made public, from the index of each archive of
-- the DFP and the ITR. The next release is estimated from them. It is public
-- market data, the same for every tenant, so the table has no RLS.
--
-- The archives already imported are read again once, to fill it: their
-- stamps are forgotten, and the statements, which a newer filing replaces,
-- are written over with the same values.

-- +goose Up
CREATE TABLE company_releases (
    cnpj        text NOT NULL CHECK (cnpj ~ '^[0-9]{2}\.[0-9]{3}\.[0-9]{3}/[0-9]{4}-[0-9]{2}$'),
    period_end  date NOT NULL,
    received_on date NOT NULL CHECK (received_on >= period_end),
    PRIMARY KEY (cnpj, period_end)
);

GRANT SELECT ON company_releases TO b3core_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON company_releases TO b3core_ingest;

DELETE FROM cvm_archives;

-- +goose Down
DROP TABLE company_releases;
