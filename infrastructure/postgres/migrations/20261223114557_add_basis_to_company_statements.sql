-- +goose Up
-- Companies without subsidiaries file individual statements only. Both bases
-- are kept, and the reader uses one per company.
ALTER TABLE company_flows ADD COLUMN basis text NOT NULL DEFAULT 'consolidated'
    CHECK (basis IN ('consolidated', 'individual'));
ALTER TABLE company_flows DROP CONSTRAINT company_flows_pkey;
ALTER TABLE company_flows ADD PRIMARY KEY (cnpj, basis, start_date, end_date);

ALTER TABLE company_balances ADD COLUMN basis text NOT NULL DEFAULT 'consolidated'
    CHECK (basis IN ('consolidated', 'individual'));
ALTER TABLE company_balances DROP CONSTRAINT company_balances_pkey;
ALTER TABLE company_balances ADD PRIMARY KEY (cnpj, basis, end_date);

-- +goose Down
DELETE FROM company_flows WHERE basis = 'individual';
ALTER TABLE company_flows DROP CONSTRAINT company_flows_pkey;
ALTER TABLE company_flows DROP COLUMN basis;
ALTER TABLE company_flows ADD PRIMARY KEY (cnpj, start_date, end_date);

DELETE FROM company_balances WHERE basis = 'individual';
ALTER TABLE company_balances DROP CONSTRAINT company_balances_pkey;
ALTER TABLE company_balances DROP COLUMN basis;
ALTER TABLE company_balances ADD PRIMARY KEY (cnpj, end_date);
