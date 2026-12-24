# Stock screener

The screener checks liquid shares against six criteria and ranks them. The data comes from the open data of the CVM, which every listed company files.

## Data

The `fundamentals` job reads the archives of `dados.cvm.gov.br`:

- **FCA** of the year, or of the year before: the register of active companies, their sector and the tickers of their shares on the exchange. Only the newest is read, because an old one would replace the names and tickers of today.
- **DFP** of every year from 2010, the first in the open data, which also holds 2009: the yearly statements.
- **ITR** of every year from 2011: the quarterly statements.

The newest archives are read first, so that the screener works early in the first run, which reads about 600 MB in an hour at most; a retry goes on where it stopped. The composition of the capital exists only from 2020, so older years have no official share count. The job refuses a date before last year. It runs on Fridays at the time of the rates job, and an admin can run it by hand. A HEAD request gives each archive a stamp from its `Last-Modified` and `Content-Length`. Archives with the stamp of the last run are skipped. Each archive is saved in its own transaction with the `market.fundamentals.imported` event.

Only consolidated statements are read: DRE, DVA, BPA, BPP and the composition of the capital. A filed period replaces a stored one only when its filing is as new or newer (`filed_for`, then `version`), so a restatement in a later DFP wins over the original. The tables (`companies`, `company_tickers`, `company_flows`, `company_balances`, `company_capital`, `cvm_archives`) hold public data and have no RLS, like the market tables. The app role may only read them.

Amounts are kept in whole reais. The CVM files state their scale (`MIL` or `UNIDADE`). Profit per share is never scaled: it is the first line under 3.99.01 named ON that is not zero, else the first line under 3.99 that is not zero.

Consolidated and individual statements are both kept. A company uses consolidated statements when it filed a full year of them, else individual ones, which companies without subsidiaries file; the two are never mixed. Statements whose accounts are all zero are left out. When a filer leaves both shares of the profit blank, the whole profit counts as the shareholders'.

## Share counts

Some companies file their count in thousands, and some change the unit from one filing to the next. The unit is decided on the count at the end of the latest full year whose profit and profit per share have the same sign, losses included: the count agrees with profit / EPS of that year within half and double, as filed or times a thousand. It is then followed through each later count, where a change of about a thousand times is a change of unit and any other change beyond half or double is reported as a jump. A count whose unit cannot be decided is not used: the market value is unknown, and so are the dividend yield and P/E.

Prices are not adjusted, and counts lag the price by up to a quarter. A session with a new distribution and an open more than 15% from the last close, after the count, is read as a split or grouping: the gap, rounded to a usual ratio (2, 10, 1/10, 1.2 and so on, within 5%), scales the count of that class. A gap of no usual ratio leaves the count unverified. Bonuses in shares below 15% are not seen.

The statement of value added is filed for the year to date only. A single quarter has no depreciation, interest on equity or dividends, so the API leaves them out and the page shows a dash. Without it, the dividend yield and net debt to EBITDA are `unknown`. Banks file cash and loans under other codes, so the page shows only their equity.

`go run ./cmd/cvmcheck` reads the archives as the job does, without writing anything. `-cnpj` prints what was read for one company; `-all` audits every listed company and flags what the screener cannot read, such as a share count that agrees with the EPS neither as filed nor in thousands.

## Dividends

The dividend yield uses the interest on equity and dividends of the DVA (7.08.04.01 and 7.08.04.02): what the company declared for the fiscal year, from the same CVM files. The user chose this over the corporate actions of B3, which tell what was paid and when, but need data from the B3 site.

One year of extraordinary dividends, from a sale of assets or a distribution of reserves, made a yield of 30% that does not repeat. So the criterion takes the average dividends of the last five full calendar years with a DVA, over today's market value, when three years at least are known and the last twelve months have a DVA; with fewer years it takes the twelve months and flags `short_history`. The twelve-month yield is shown beside it. The payout, over twelve months and over five years, and the P/L over the average profit of five years are shown too. Flags warn of what may not repeat:

- `dividend_may_not_repeat`: the twelve months paid more than 1.5 times the average of five years, more than the profit, or without a profit.
- `unusual_profit`: the profit of the twelve months is more than twice the median of five years.

The average is over today's price, not each year's: the prices of older years are kept only for the years of history chosen in the settings.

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

## Choosing the screen

Each criterion is required, counted or ignored. A required criterion leaves out the shares that fail it, and those whose data does not decide it, which the page counts apart; a criterion that does not apply, such as the margin of a bank, leaves nobody out. An ignored criterion leaves the score and the MGD rank, and its column is greyed. The lowest score keeps the decent (at most two criteria missed) or the top shares. The order is the MGD rank unless another is chosen: the score, the traded value or one criterion, better values first and unknown last, with the rank breaking ties.

The form writes the settings in every limit and marks them as the default, and the page sends only the limits that differ. The response carries the limits in force and the settings apart. The choices that differ from the settings are summed up above the form, which starts closed on a phone. Three ready screens fill the form: dividends, value and quality.

## The table

The results are a dense table, like the screeners of brokers: the share and its name on one line, the close, the change of the day and a small chart of three months, then the score and the figures, with the head and the first column fixed while the table scrolls sideways. A criterion shows its mark (✓ or ✗) and value without tinting the cell; an unknown value is a dash. A dividend yield that may not repeat carries a warning mark with the reason. The columns are a choice of the browser, kept beside the language and the theme: the twelve-month yield, the payout and the MGD rank wait in the menu. The order can also follow the change of the day, the market value and the P/VP. A phone shows each share as a card. The statements of a company are on the page of the asset, and the old fundamentals page sends there.

## Not built

- Units such as SANB11 and TAEE11: the price and liquidity come from the ON and PN.
- ON and PN with different rights are priced as the same shares.

- Ceiling prices (Bazin, Graham, Lynch, DCF) with a margin of safety.
