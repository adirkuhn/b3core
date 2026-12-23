# Stock screener

The screener checks liquid shares against six criteria and ranks them. The data comes from the open data of the CVM, which every listed company files.

## Data

The `fundamentals` job reads the archives of `dados.cvm.gov.br`:

- **FCA** of the year, or of the year before: the register of active companies, their sector and the tickers of their shares on the exchange.
- **DFP** of the year and the six years before: the yearly statements.
- **ITR** of the year and the year before: the quarterly statements.

It runs on Fridays at the time of the rates job, and an admin can run it by hand. A HEAD request gives each archive a stamp from its `Last-Modified` and `Content-Length`. Archives with the stamp of the last run are skipped. Each archive is saved in its own transaction with the `market.fundamentals.imported` event.

Only consolidated statements are read: DRE, DVA, BPA, BPP and the composition of the capital. A filed period replaces a stored one only when its filing is as new or newer (`filed_for`, then `version`), so a restatement in a later DFP wins over the original. The tables (`companies`, `company_tickers`, `company_flows`, `company_balances`, `company_capital`, `cvm_archives`) hold public data and have no RLS, like the market tables. The app role may only read them.

Amounts are kept in whole reais. The CVM files state their scale (`MIL` or `UNIDADE`). Profit per share is never scaled. Some companies state their share count in thousands; the count is corrected when the profit divided by the EPS of the latest full year agrees with the count times a thousand. Both come from that one year: the twelve months' profit against a year's EPS would mistake a change of profit for a count in thousands, as it did for AXIA.

The statement of value added is filed for the year to date only. A single quarter has no depreciation, interest on equity or dividends, so the API leaves them out and the page shows a dash. Without it, the dividend yield and net debt to EBITDA are `unknown`. Banks file cash and loans under other codes, so the page shows only their equity.

`go run ./cmd/cvmcheck` reads the archives as the job does, without writing anything. `-cnpj` prints what was read for one company; `-all` audits every listed company and flags what the screener cannot read, such as a share count that agrees with the EPS neither as filed nor in thousands.

## Dividends

The dividend yield uses the interest on equity and dividends of the DVA (7.08.04.01 and 7.08.04.02): what the company declared for the fiscal year, from the same CVM files. The user chose this over the corporate actions of B3, which tell what was paid and when, but need data from the B3 site.

## Criteria

The figures are the last twelve months: the last full year, or the year to date plus the last year minus the same months of that year.

| Criterion | Formula | Passes (default) |
|---|---|---|
| Dividend yield | (JCP + dividends of the DVA) / market value | above 6% |
| P/E | market value / profit of the shareholders | 3 to 15 |
| ROE | profit of the shareholders / equity without minorities | at least 12% |
| Net margin | net income / revenue | at least 10% |
| Net debt / EBITDA | (loans − cash − short-term investments) / (EBIT + D&A) | below 3, net cash passes |
| Profit growth | yearly growth of the profit over 5 years | above 0 |

The market value prices each class of shares at the close of its most traded ticker. A missing class takes the price of the other. A criterion is `unknown` when the data does not decide, for example growth from a loss or ROE over a negative equity. Banks, insurers and other financial companies have no margin or EBITDA in the usual sense, so those two criteria are `not_applicable` for them.

The score counts the criteria passed. The page shows a tier from the criteria that apply and did not pass: none is the top, one or two is decent, more is avoid. With six criteria this is 6, 4 to 5 and 3 or less.

The MGD rank sums the positions of each share on dividend yield, ROE and margin (higher first) and on P/E and net debt to EBITDA (lower first). A missing value takes the last position. The lowest sum comes first.

## Liquidity

Only shares that trade at least R$ 2.5 million a session on average over 21 sessions are screened. Tickers whose last close is more than ten days older than the newest are left out, because they no longer trade.

The thresholds and the liquidity gate are settings of the `screener` group. Each can be replaced for one request.

## API

- `GET /api/v1/screener`: the ranked shares, one page at a time, with the sectors of the liquid shares and the thresholds in force.
- `GET /api/v1/assets/{ticker}/fundamentals`: the company that lists a share, its periods, last balance sheet and share count, and its evaluation.

## Not built

- Ceiling prices (Bazin, Graham, Lynch, DCF) with a margin of safety.
