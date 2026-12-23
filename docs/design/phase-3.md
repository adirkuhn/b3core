# Phase 3: market data and quantitative engine

Written and decided autonomously, as the user asked. The sources below were checked on 2026-12-20.

## Sources

| Data | Source | Notes |
|---|---|---|
| Daily prices of equities and options | `COTAHIST_D<ddmmyyyy>.ZIP` from `bvmf.bmfbovespa.com.br` | 404 on days without trading. Old days stay available, so history is loaded day by day through the same code |
| Selic and CDI | Central Bank series 1178 and 4389 | 404 when a range has no values |
| Delayed quotes | `cotacao.b3.com.br/mds/api/v1/instrumentQuotation/<ticker>` | Not documented by B3. Off by default |
| Instrument registry (UP2DATA) | `arquivos.b3.com.br` | Needs a captcha token, so it is not automated |
| Instrument registry and price report | `www.b3.com.br/pesquisapregao/download?filelist=IN<yymmdd>.zip` and `PR<yymmdd>.zip` | Found later on 2026-12-20, needs no captcha. Not imported yet, see [phase 6](phase-6.md) |

COTAHIST replaces the registry for what we need: an option and its underlying share the same ISIN, and an `E` in the fifth position of the short name marks European exercise. Some Ibovespa options have an empty strike in reais, so index options use the strike in points. Implied volatility is our own. The reference volatility of B3 was found later, see [phase 6](phase-6.md).

Hosts are fixed in code, not configurable, so that an admin account cannot direct requests to internal hosts.

## Decisions

- **Market data belongs to no tenant.** Its tables have no `tenant_id`. The app and admin roles read them and only the new role `b3core_ingest` writes them.
- **The ingest role is isolated.** It reads files from the internet, so it has no access to users, sessions, tenants or secrets, and it records events of the system tenant only.
- **Jobs are rows in `job_runs`.** The process `cmd/ingest` adds due runs, claims waiting ones with `SKIP LOCKED` and runs them oldest date first. A manual trigger only adds a row. One transaction stores the data and its domain event, and a second one the result of the run. An import can be repeated without harm, so a crash between the two only repeats it.
- **Option values are computed on import**, when price, strike, spot and rate of the same day are at hand. Strikes are stored per day, because B3 lowers them when a share goes ex-dividend.
- **Indicators and regime are computed on reading** from daily bars. Nothing can be stale, and new thresholds apply at once.
- **Corporate actions:** COTAHIST prices are not adjusted. B3 raises the distribution number of a share on the day of a dividend, split or grouping. When that number changes and the price opens more than 15% away, the gap is a corporate action. If it is a usual ratio (2, 10, 1/10, 1.2 and so on, within 5%), the sessions before it are divided by the ratio, so the chart and the analysis read on through a split instead of seeing a crash; the bars API does the same unless `adjusted=false`. Any other such gap, such as a large special dividend, still starts a new history for the analysis. Dividends are not adjusted, and neither are bars of minutes. Scenarios and backtests still stop at a split, because the options change with it. Over the 69 sessions until 2026-12-18, all 20 gaps above 40% with a new number were splits or groupings, and all 72 with the same number were market moves.

## Model

- Black-Scholes with the Selic rate and business days over 252, the Brazilian convention. Since B3 lowers strikes by dividends, no dividend yield is used. For American puts the volatility is slightly overstated, because early exercise has a value that the model ignores.
- Implied volatility: Newton-Raphson, kept inside a bracket by bisection. No value is given for a price outside the no-arbitrage bounds.
- At-the-money volatility of an asset: the mean of the call and put closest to the spot price, in the expiry closest to 21 business days among those between 5 and 63.
- IV Rank: position of today's value between the lowest and highest of the last 252 sessions. Shown with the number of sessions, and absent below 20.
- Regime: uptrend, downtrend, range, bullish reversal or bearish reversal. The score is the share of checks that support the regime, and each check is shown. It is a measure of agreement, not a probability measured on outcomes.

## Calendar

Computed: B3 holidays, holiday eves, Carnival, year end, business days to the monthly expiry (third Friday, or the session before), Brazilian and US elections, World Cup and Olympic years. Listed: Copom meetings, which the Central Bank publishes a year ahead.

## Contracts

For logged in users: `/api/v1/assets`, `/api/v1/assets/{ticker}`, `.../bars`, `.../analysis`, `.../options`, `/api/v1/options/{ticker}` and `/api/v1/calendar/{date}`. For platform admins: `/api/v1/admin/jobs` and `/api/v1/admin/jobs/{name}/runs`.

Quotes stay behind the login. API keys can read them too since phase 5.

## Build order

1. Calendar, pricing and chart analysis (pure domain).
2. Market tables, role and repositories.
3. COTAHIST parser, Central Bank and quotes clients.
4. Jobs, scheduler and `cmd/ingest`.
5. Read API and admin API for jobs, with the jobs screen.
6. AppSec review.
