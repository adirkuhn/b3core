# Quotes of the user's Profit, through RTD

Status: built on 2026-12-28. See "As built" at the end for where it differs
from the proposal. The cadences and limits changed on 2026-12-29: see
`docs/design/profit-focus.md`.

## Goal

Price the watchlist and the entries of option structures during the session
with the live quotes of the user's own Profit Pro, shares and options alike.
Today options only have the delayed quotes of B3 ("B3, 15 min de atraso"),
because the MetaTrader 5 of brokers such as BTG has no options.

## What the probe found

A read-only probe (Go, outside the repository) connected to the local Profit
on 2026-12-28 as Excel does and read PETR4, BBAS3, BOVA and four PETR4 calls.

- Profit registers the RTD server `RTDTrading.RtdServer`, served out of
  process by `profitchart.exe`, so a 64-bit Go client works. Profit must be
  open and logged in.
- A topic is `<TICKER>_B_0` and a field. Profit pushes `UpdateNotify` on each
  trade, and `RefreshData` returns only the changed topics.
- Fields:

  | Field | Meaning | Note |
  |---|---|---|
  | `DAT`, `HOR` | date and time of the last trade | text, B3 time (`America/Sao_Paulo`), not the computer's |
  | `ULT` | last price | |
  | `ABE`, `MAX`, `MIN` | open, high, low of the session | |
  | `FEC` | previous close | |
  | `OCP`, `OVD` | best bid, best ask | live even when the option has not traded for days; 0 means no offer |
  | `NEG`, `QTT`, `VOL` | trades, quantity, volume in reais | |
  | `PEX` | strike, adjusted for dividends | 0 on shares |
  | `VEN` | expiry | `-` on shares, `01/01/9999` on generic tickers |
  | `VAR` | change in percent | |

- Prices carry float noise (`14.450000000000001`): round to cents.
- Generic tickers such as `BOVA` have no bid or ask: subscribe the traded code
  (`BOVA11`).
- The field of the size at the best price is not known yet (`QOC` and `QOV`
  return nothing). It is left out.

## Licence and privacy

The quotes come under the Profit licence of the user, so they are private to
the user, as the bars of MetaTrader 5 are. No market data route serves them,
they never reach another user or tenant, and the collector never reads, asks
for or sends the Profit login. Profit files are never read: only the RTD
interface Profit itself offers. The user reads the terms of Profit about
automated reading.

## Collector: `tools/profitcollector`

- Go, built as one `profitcollector.exe` for Windows (`GOOS=windows`), no runtime
  to install. COM through `go-ole`, with the `IRTDUpdateEvent` callback
  written by hand.
- The b3core key lives in the Windows Credential Manager, never in a file or on
  the command line. It only talks to b3core over https.
- On start and every 10 minutes it reads `GET /api/v1/realtime/tickers` and
  subscribes the listed tickers, unsubscribing those that left.
- It keeps the newest quote of each ticker and, every 15 seconds, sends what
  changed since the last push, in pushes of at most 2000 quotes.
- It reads `DAT` and `HOR` as B3 time, sends `traded_at` in UTC, and stamps
  `quoted_at` with the time it read the bid and the ask. Zero bids, asks and
  strikes, `-` and `01/01/9999` become null.
- It stops cleanly on Ctrl+C or when Profit closes (`Disconnect`), and tries
  again every minute while Profit is closed.
- Pure parts (parsing fields, building pushes) are tested on Linux; the COM part
  is behind an interface with a fake in tests.

## Contracts (OpenAPI 3.1)

### `GET /api/v1/realtime/tickers` (changed, additive)

Adds `options`: the option tickers to follow, at most 1000.

- legs of the watched entries and of open journal trades;
- if the user turns it on, the chain around the money of each watched share:
  the two nearest monthly expiries, ten strikes each side, calls and puts.

`shares` stays as today, so `mt5collector` keeps working.

### `POST /api/v1/realtime/quotes` (new)

```yaml
RealtimeQuotesInput:
  type: object
  required: [source, quotes]
  additionalProperties: false
  properties:
    source: { type: string, enum: [profit] }
    quotes:
      type: array
      minItems: 1
      maxItems: 2000
      items: { $ref: "#/components/schemas/RealtimeQuote" }
RealtimeQuote:
  type: object
  required: [ticker, quoted_at]
  additionalProperties: false
  properties:
    ticker: { type: string, pattern: "^[A-Z0-9]{4,12}$" }
    last: { type: [number, "null"], minimum: 0 }
    bid: { type: [number, "null"], minimum: 0 }
    ask: { type: [number, "null"], minimum: 0 }
    open: { type: [number, "null"], minimum: 0 }
    high: { type: [number, "null"], minimum: 0 }
    low: { type: [number, "null"], minimum: 0 }
    previous_close: { type: [number, "null"], minimum: 0 }
    trades: { type: [integer, "null"], minimum: 0 }
    volume: { type: [number, "null"], minimum: 0 }
    traded_at: { type: [string, "null"], format: date-time }
    quoted_at: { type: string, format: date-time }
RealtimePush:   # reused: { received, kept }
```

- Only a key of the `realtime` kind may push (`REALTIME_KEY_REQUIRED`). That key
  reaches only the realtime routes (`REALTIME_KEY`).
- At most 8 pushes a minute per key (`RATE_LIMITED`) and a 1 MiB body.
- `quoted_at` is at most 10 minutes old and at most one minute in the future.
- Tickers outside the list of `GET /realtime/tickers` are dropped and counted
  out of `kept`.
- Response `200 RealtimePush`. Errors: 400 validation, 401, 403 key kind, 413,
  429, 503 with `Retry-After`.

### `GET /api/v1/realtime/quotes?tickers=` (new)

Reads one's own latest quotes, at most 50 tickers. The page of a share and the
watchlist show them labelled "tempo real (Profit), HH:MM".

## Storage

Migration `realtime_quotes`:

- `tenant_id`, `user_id`, `ticker`, `source`, the fields above, `received_at`;
  primary key `(tenant_id, user_id, ticker)`, so only the newest quote is kept.
- The upsert only replaces a row when the new `quoted_at` is later, so a late
  push never overwrites a newer quote.
- RLS is forced, with a policy on tenant and user, and the API role gets
  SELECT, INSERT and UPDATE. An isolation test covers it. The ingest job
  deletes rows older than 7 days.

## Events

`realtime.quotes.received` `{source, received, kept}`, subject the user, through
the outbox in the same transaction as the upsert. It goes into
`docs/events.md`.

## Use

- The worker's `watch_quotes_checker` handles `realtime.quotes.received` as it
  handles `market.delayed_quotes.updated`. For each leg it prefers the Profit
  quote when its `quoted_at` is within 15 minutes, else the delayed quote of
  B3.
- A leg bought is priced at the ask and a leg sold at the bid; the last price
  only when there is no offer.
- Notifications carry `source: profit` and `quoted_at`, shown as "tempo real
  (Profit), HH:MM". A level or entry is still told once a day, whichever check
  sees it first.
- Watched shares are checked against the last price, as the bars of MT5 are.
- The spread (`ask - bid`) of each leg is shown beside the entry, so an entry is
  not judged only on a stale last price.

## Write path and the queue

Pushes write straight to Postgres in one tenant transaction, together with the
outbox event. The volume is small: ~860 tickers, one push every 15 seconds
with only the changes, at most ~3,500 rows a minute.

The use case writes through a `QuoteSink` port. If measurement shows the API
waiting on the database, the sink can become a JetStream publish (`202
Accepted`) with a worker that upserts under the user's tenant, without
touching the domain or the contract beyond the status code.

Failures are safe to retry because a quote is a latest value:

- The collector marks every changed ticker dirty and clears the mark only when
  b3core answers `200`, so a failed push is resent whole with newer values.
- One statement per push (`INSERT ... SELECT FROM unnest(...)`), and a 5-second
  statement timeout. On timeout or a database error the route answers `503`
  with `Retry-After` (in the contract).
- The collector backs off (15 s, 30 s, 60 s, at most 2 min) and returns to
  15 seconds after the first success.
- Pushes of one user are serialised with a transaction-level advisory lock on
  the user, so two pushes never fight over the same rows.

A queue would not help here: while the database is down a worker only piles
up quotes that are stale when it catches up, and it adds latency, a second
tenant context and an event outside the transaction.

**Decided with the user:** write straight, with the safeguards above. The
chain around the money is in, behind a user setting.

## Acceptance criteria

1. A quote of one user is never read by another user or tenant (isolation test).
2. A push over 2000 quotes, over 1 MiB, with a key of another kind or over the
   rate is refused with the documented error.
3. An older quote never replaces a newer one.
4. A Profit quote older than 15 minutes is not used; the delayed quote of B3
   is used instead.
5. A realtime key reaches no route other than the realtime ones.
6. An entry reached through Profit is told once, with `source: profit`.
7. The collector parses every field of the probe, turns the empty values into
   null and reads `HOR` as B3 time (unit tests on the recorded values).
8. `GET /realtime/tickers` stays compatible with `mt5collector`.

## Steps

1. Contract, migration, repository, use case and routes for quotes, test-first.
2. `watch_quotes_checker` prefers the Profit quotes; labels in the web.
3. `tools/profitcollector` with README, build target and tests.
4. Options around the money in `GET /realtime/tickers`, behind a user setting.

## As built

- **Key:** the existing key of the `realtime` kind sends bars and quotes; no
  new kind. It reaches `GET /realtime/tickers`, `POST /realtime/bars` and
  `POST /realtime/quotes` only.
- **What to follow:** `GET /api/v1/realtime/tickers` adds `options` and takes
  `chain=true`. The setting of the chain is the collector's `--chain` flag, on
  by default, not a setting stored in b3core.
- **What a push keeps:** shares of the watchlist, options whose root (the
  first four letters) is that of a watched share, and options of open trades.
  This is checked cheaply on every push instead of rebuilding the list.
- **History:** at the user's request the last quote of each minute is kept in
  `realtime_quote_minutes`, pruned with `realtime.retention_days`, and read by
  `GET /api/v1/realtime/quotes/{ticker}` (two days, at most 600). The newest
  quote of each ticker is in `realtime_quotes`. Both tables force RLS on the
  tenant; queries filter on the user, as `realtime_bars` does.
- **Reads:** `GET /api/v1/realtime/quotes?tickers=` (at most 50) gives the
  latest quote with its spread. The watchlist and the page of a share show it
  while fresh, else the bar of MetaTrader 5.
- **Write path:** `realtime.QuoteSink`, implemented by
  `postgres.RealtimeQuoteRepository`: one statement for both tables after
  `pg_advisory_xact_lock` on the user, under a 5-second `statement_timeout`.
  A timeout, a lock timeout or a deadlock is `realtime.ErrBusy`, answered `503
  SERVICE_BUSY` with `Retry-After: 15`. An invalid push is `400 INVALID_QUOTES`.
- **Check:** the worker's `watch_live_checker` handles
  `realtime.quotes.received` with `watch.CheckLive` for the user of the push,
  and records `watch.quotes.checked`. A push that kept nothing is skipped.
- **Collector:** `tools/profitcollector`, Go, in the main module. The book,
  the client and the loop are tested on Linux; the COM feed and the
  Credential Manager are Windows-only files, vetted with `GOOS=windows` in
  `make check`. `make profitcollector` builds the `.exe`. Each quote is stamped
  with the time of the push, since RTD keeps every value current while
  Profit is connected; when Profit closes or fails its heartbeat the collector
  stops pushing and opens the feed again a minute later. Checked end to end on
  2026-12-28 against the user's Profit and a fake b3core.
- **The page of a share, live:** `GET /api/v1/realtime/quotes?underlying=PETR4`
  (not with `tickers`) returns the quotes of the last 15 minutes of the share
  and of its options, the share first, at most 1000. The page of the share
  reads it again every 15 seconds while the tab is shown, waiting up to two
  minutes after failures, and shows the price at the top and the last, bid
  and ask of the options Profit sent in bold, briefly marked when they
  change. The other options keep the prices of the last close. The
  probabilities and greeks are still those of the close.
