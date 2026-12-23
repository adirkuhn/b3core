-- What listed companies file with the CVM, read from its open data: the
-- register (FCA) and the consolidated statements (DFP and ITR). It is public
-- market data, the same for every tenant, so the tables have no RLS. Amounts
-- are in whole reais. Each row keeps the filing it came from, so that a later
-- filing or a higher version replaces it and an older one does not.

-- +goose Up
CREATE TABLE companies (
    cnpj       text PRIMARY KEY CHECK (cnpj ~ '^[0-9]{2}\.[0-9]{3}\.[0-9]{3}/[0-9]{4}-[0-9]{2}$'),
    cvm_code   text NOT NULL CHECK (cvm_code ~ '^[0-9]{1,10}$'),
    name       text NOT NULL CHECK (length(name) BETWEEN 1 AND 300),
    sector     text NOT NULL CHECK (length(sector) <= 200),
    activity   text NOT NULL CHECK (length(activity) <= 2000),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE company_tickers (
    ticker text PRIMARY KEY CHECK (ticker ~ '^[A-Z][A-Z0-9]{3}[0-9]{1,2}$'),
    cnpj   text NOT NULL REFERENCES companies (cnpj) ON DELETE CASCADE,
    class  text NOT NULL CHECK (class IN ('ON', 'PN'))
);
CREATE INDEX company_tickers_cnpj ON company_tickers (cnpj);

CREATE TABLE company_flows (
    cnpj               text NOT NULL,
    start_date         date NOT NULL,
    end_date           date NOT NULL CHECK (end_date >= start_date),
    filed_for          date NOT NULL,
    version            integer NOT NULL CHECK (version >= 0),
    revenue            bigint NOT NULL,
    ebit               bigint NOT NULL,
    net_income         bigint NOT NULL,
    controller_income  bigint NOT NULL,
    d_and_a            bigint NOT NULL,
    interest_on_equity bigint NOT NULL,
    dividends          bigint NOT NULL,
    eps                double precision NOT NULL,
    PRIMARY KEY (cnpj, start_date, end_date)
);

CREATE TABLE company_balances (
    cnpj        text NOT NULL,
    end_date    date NOT NULL,
    filed_for   date NOT NULL,
    version     integer NOT NULL CHECK (version >= 0),
    cash        bigint NOT NULL,
    investments bigint NOT NULL,
    short_debt  bigint NOT NULL,
    long_debt   bigint NOT NULL,
    equity      bigint NOT NULL,
    minority    bigint NOT NULL,
    PRIMARY KEY (cnpj, end_date)
);

CREATE TABLE company_capital (
    cnpj               text NOT NULL,
    end_date           date NOT NULL,
    filed_for          date NOT NULL,
    version            integer NOT NULL CHECK (version >= 0),
    ordinary           bigint NOT NULL CHECK (ordinary >= 0),
    preferred          bigint NOT NULL CHECK (preferred >= 0),
    treasury_ordinary  bigint NOT NULL CHECK (treasury_ordinary >= 0),
    treasury_preferred bigint NOT NULL CHECK (treasury_preferred >= 0),
    PRIMARY KEY (cnpj, end_date)
);

-- The version of each archive read, so that unchanged archives are skipped.
CREATE TABLE cvm_archives (
    name        text PRIMARY KEY CHECK (name ~ '^[a-z]{3}_cia_aberta_[0-9]{4}$'),
    stamp       text NOT NULL CHECK (length(stamp) <= 200),
    imported_at timestamptz NOT NULL DEFAULT now()
);

GRANT SELECT ON companies, company_tickers, company_flows, company_balances, company_capital TO b3core_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON companies, company_tickers, company_flows, company_balances, company_capital, cvm_archives TO b3core_ingest;

-- +goose Down
DROP TABLE cvm_archives, company_capital, company_balances, company_flows, company_tickers, companies;
