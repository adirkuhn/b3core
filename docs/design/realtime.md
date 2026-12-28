# Prices during the session

Two sources tell the watchlist during the session, besides the check after it.

## Bars of the user's MetaTrader 5

- `tools/mt5collector` runs on the Windows computer of the user, next to a
  logged-in MetaTrader 5. Task Scheduler starts it every 5 minutes. It reads
  `GET /api/v1/realtime/tickers`, takes the M5 bars of those shares from the
  terminal and sends them with `POST /api/v1/realtime/bars`.
- It needs an API key of access `realtime`, kept in the Windows Credential
  Manager. Such a key reaches only those two routes (`REALTIME_KEY` otherwise),
  and only such a key may push (`REALTIME_KEY_REQUIRED`). One push a minute per
  key, at most 500 bars, each aligned to 5 minutes, at most 48 hours old and
  never in the future. The collector never reads or sends the broker login.
- Bars live in `realtime_bars`, per tenant and user, under forced RLS. Bars of
  shares outside the watchlist are dropped. They are pruned after
  `realtime.retention_days` (30 by default, 1 to 90).
- The bars come under the licence of the broker, so they are private to the
  user: `GET /api/v1/realtime/{ticker}` reads one's own bars, and no market data
  route serves them.
- Each push checks the buy and sell prices of the watchlist against the bars of
  the day, on session days only, and records `realtime.bars.received`.
  Notifications carry `source: mt5` and `quoted_at`, shown as
  "tempo real (MT5), HH:MM".

## Quotes of the user's Profit

- `tools/profitcollector` reads the shares and options the user follows from
  the RTD server of Profit Pro and sends them to `POST /api/v1/realtime/quotes`
  every 15 seconds. See `docs/design/profit-rtd.md`.
- On `realtime.quotes.received` the worker's `watch_live_checker` prices the
  entries and levels of that user with quotes of the last 15 minutes, told as
  `source: profit`, "tempo real (Profit), HH:MM".

## Entries from the delayed quotes of B3

- MetaTrader 5 of brokers such as BTG has no options. The `quotes` job also
  fetches the legs of the ideas whose structures users follow, through the
  SECURITY DEFINER function `watched_option_tickers(100)`, at most 100 option
  tickers a round, into `option_delayed_quotes`.
- On `market.delayed_quotes.updated`, the worker's `watch_quotes_checker`
  re-prices the ideas of the last session with quotes fetched today, every leg
  quoted, and tells an entry reached with `source: b3_delayed` and the time of
  the oldest leg, shown as "B3, 15 min de atraso, HH:MM". It records
  `watch.quotes.checked` per tenant.
- An admin turns it on by setting `jobs.delayed_quotes_minutes`, such as 15.

## Once a day

Intraday and end-of-session notifications share the unique key of
`notifications`, which leaves out the source, so each level or entry is told
once a day, whichever check sees it first.
