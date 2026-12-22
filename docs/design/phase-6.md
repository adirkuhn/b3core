# Phase 6: all files of B3

**Status: approved. PE and PR are imported into the options (see "Progress").** The [file reference](../reference/b3-files.md) describes each file and how it was checked.

## Goal

Import every file that B3 publishes per session, on schedule, with its meaning documented and its records available through the API.

## What is imported

| Group | Files | Stored as | Used for |
|---|---|---|---|
| Prices | PR | Typed table | Open interest, best offers, futures and settlement prices |
| Options | PE, RE | Typed tables | Reference premium and volatility of B3 |
| Registry | IN | Typed tables of shares, options and futures | Exercise style, lot size, shares issued, listing dates |
| Rates | TS | Typed table | Risk-free rate per expiry instead of one Selic rate |
| Indices | IR | Typed table | Ibovespa and market breadth |
| Dividends | Website, per company | Typed table | Adjusted charts |
| Intraday prices | Trades of `arquivos.b3.com.br` | Typed table | Candles of 5 to 240 minutes. Only about 20 sessions stay online, so history starts with the first import |
| Reference | II, ID, PU, RF, CT, CV, MM | Records | API |
| Fees | TX, VA, UN, DI | Records | Costs in the journal, later |
| Risk | MT, LD, LA, FP, FR, AI, PG, MP, MO, CN | Records, last 5 sessions | API |

**Not imported**

- **Risk scenarios and MatrizRisco.** One session is 27 GB to download, and the surface file alone is 24 GB. This machine has about 11 GB free.
- **SPRE, SPRD and SecurityList.** They repeat PR and IN. Ticks and order sizes of SecurityList can follow when something needs them.
- **Files that B3 stopped.** BE, PT, IC, IV, IS, RV, HF, LB and GL stay in the reference only.
- **The other files of `arquivos.b3.com.br`**, which need a captcha. The trades do not.

## Decisions

- **One catalogue describes all files.** `domain/b3file` declares code, title, group, format, schedule and fields of each file. The parsers, the jobs, the API and `docs/reference/b3-files.md` come from it. `go run ./cmd/filecatalog` writes the page, and a test fails when it is stale, like the event catalogue. A field without documentation does not compile into the catalogue test.
- **Three parsers, not thirty:** separated text, fixed width and XML. Each reads a stream and is driven by the catalogue. PR and IN get their own mapping to typed tables.
- **Versions are merged.** All versions in an archive are read by time, and the newest value of each instrument wins. The last version of PR alone would lose options on their expiry day.
- **An empty archive means "not published".** The run waits and tries again, like today.
- **One job per file**, so that each has its own runs, errors and retries. Job names are `b3_pr`, `b3_pe` and so on. The admin page groups them.
- **The volatility of B3 comes first.** The chain shows it and IV Rank uses it. Our own remains when B3 has none. The suggestions change with this, so their backtest is run again and compared before the switch.
- **Records** are rows of `b3_records` with file, session, position and the fields as JSON, checked against the catalogue on import.

## Schedule

In São Paulo, on sessions. Each is a setting. A run that is too early tries again.

| Time | Files |
|---|---|
| 21:00 | COTAHIST, PR, PE, RE, TS, IR, IN, II, ID, PU, RF, CT, CV, MM, dividends, minute prices |
| 09:00 next day | Risk, DI |
| 09:00 on the first day of the month | TX, VA, UN |

Runs go one after the other, as today. The job `history` also loads old sessions of PR, PE, TS and IR.

## Storage

Estimates, to be measured in the first step: PR about 2.7 GB per year and PE about 1.3 GB, with indexes. Risk records are about 65 MB per session, which is why only 5 sessions are kept. New setting `b3.risk_sessions`, 5 by default. Downloaded files are not kept.

## Contract

All are new or only add fields, so nothing breaks. Lists are paged with a cursor and at most 100 items.

| Method and path | Result |
|---|---|
| `GET /api/v1/b3-files` | The catalogue with the last imported session of each file |
| `GET /api/v1/b3-files/{code}` | One file with its fields: name, type, unit, meaning and example |
| `GET /api/v1/b3-files/{code}/records?date=&cursor=&limit=` | Records of a session |
| `GET /api/v1/futures?asset=&cursor=&limit=` | Futures with settlement price and open interest |
| `GET /api/v1/curves/{curve}?date=` | Points of a curve: days and rate |
| `GET /api/v1/indices`, `GET /api/v1/indices/{ticker}/bars` | Indices and their history |
| `GET /api/v1/assets/{ticker}/dividends` | Dividends, newest first |
| `GET /api/v1/assets/{ticker}/minutes?date=` | Minute prices of a session |
| `GET /api/v1/assets/{ticker}/options` | Adds `open_interest`, `reference_premium`, `reference_volatility` |

Example of `GET /api/v1/b3-files/PE`:

```json
{
  "code": "PE",
  "uri": "urn:b3lab:b3-file:PE",
  "title": "Reference premium and volatility of equity options",
  "group": "options",
  "format": "separated",
  "schedule": "21:00",
  "last_date": "2026-12-18",
  "fields": [
    { "name": "volatility", "type": "number", "unit": "percent", "description": "Volatility for this strike, per year", "example": 30.7363511622 }
  ]
}
```

Errors use the shared schema: `B3_FILE_NOT_FOUND`, `CURVE_NOT_FOUND`, `INVALID_DATE`. The setting `api.market_data` covers all of these paths for API keys.

## Events

`market.b3_file.imported` with file, session, number of records and versions. Recorded in the transaction that stores the data.

## Row-level security

Market data belongs to no tenant, as in phase 3. Only `b3core_ingest` writes the new tables, and the app and admin roles read them. A test proves that the app role cannot write.

## Security

- Hosts stay fixed in code. The file code of a request is looked up in the catalogue and never becomes part of an address or a path.
- Nested archives are limited in depth, number of files and unpacked size, counted while reading: 1 GB for IN, 300 MB per version of PR and 200 MB for the others.
- `.ex_` files are only read as ZIP. XML is read without external entities.

## Acceptance criteria

1. Importing the same session twice gives the same rows.
2. An option that is missing in the last version of PR on its expiry day is still imported.
3. An empty answer is tried again and does not count as success.
4. A line that does not match the catalogue fails the run and names file, line and field. Nothing of that session is stored.
5. IN is imported with less than 200 MB of memory.
6. Every field of every file is documented, and the reference page matches the catalogue.
7. The app role cannot write market data.

## Storage and history

Built before the rest of this phase, because a longer history multiplies every byte of a row.

- An option is stored once in `options`, with its ticker, expiry, underlying asset, type, style and its first and last session. `option_prices` keeps one row per option and session.
- Prices are whole numbers of 0.0001, the smallest tick of B3, in 8 bytes. Some options trade below one cent and index options in points pass the range of 4 bytes. The strike stays in the daily row, because B3 lowers it after dividends.
- The Greeks are not stored. `market.NewValuation` computes them when read, from the volatility, the close of the underlying asset and the last Selic rate of the day.
- The view `option_quotes` gives the old shape, so the API did not change.
- Measured on 96 sessions: 338 MB became 211 MB, about 160 bytes per option and session. Reading the options of a day takes about 20 ms, whatever the length of the history, because only options alive on that day are read.
- The setting `market.history_years`, 2 by default and 0 to 100, keeps the history complete. Every session the schedule starts the history job from that many years ago, but never before 2 January 1998: until then B3 named assets in a form, such as `PET 2`, that no ticker of today continues. It plans only missing sessions, after all other runs, and downloads nothing when none is missing.
- Sessions of the current and the previous year come from the daily files. Each older year is one run of `yearly_prices`, which streams the annual COTAHIST file and saves its missing sessions one by one, so that a stopped run continues where it was. A year whose run succeeded is not planned again, because the calendar does not know every old holiday. That run may take an hour; the others ten minutes.
- The setting `market.option_history_years`, 2 by default, keeps option prices and plans PE and PR only for that many years. Older sessions keep equities, funds, BDRs and indices. PE starts on 4 November 2016 and PR on 2 January 2018. Options of a session without a known rate are kept without a value.
- A process that stops gives its run back at once instead of waiting until it is stale.
- History runs are claimed by job, then newest session first: rates, daily prices, yearly files, PE, PR, intraday. With a backlog of years, the latest close is in within minutes and the option files of old sessions come last. Each session depends only on its own file and the rate of that day, so the order does not change any result.
- While the market misses sessions before today, as while the history import runs, the analysis says `outdated`. The asset page then shows the delayed quote as the main price when there is one, warns with the date of the last close, and hides trend, levels, ideas and the option analysis; suggestions, evaluations and saved positions are refused with 409 `OUTDATED_PRICES`. The rule compares the newest session of any asset, so an illiquid asset that did not trade is not outdated.
- A run that the settings make useless, such as delayed quotes with an interval but no tickers, fails at once with the reason instead of reporting success with no records.

Expected size of two years with this phase: about 12,700 traded options and 28,100 untraded ones with open interest per session. Untraded rows have no trade prices, so about 100 bytes instead of 160: 2 to 2.5 GB in all.

## Progress

PE and PR are built, before the catalogue, because the redesign needs their data and they have their own mapping:

- Jobs `b3_pe` at the time of the daily prices, and `b3_pr` the next morning at the time of the rates, because the last version of PR appears after midnight and the third had the most records. The history job plans both for missing sessions.
- `option_prices` got `open_interest`, `reference_premium` and `reference_volatility`. Options that were not traded but are known from an earlier trade get a row without trade prices. Options never traded in the imported history wait for IN.
- PR names no expiry, so its ticker means the option alive on the date with the nearest expiry. Records dated another session are skipped: 11 futures carry the next session in every version.
- `b3_file_sessions` records each imported file and session, for the history and the file API.
- Measured on 2026-12-18: PE matched 40,865 options in 14 s and PR 39,617 in 19 s with 155 MB of memory. 12,669 rows had trades and 28,196 did not.

## Build order

1. ~~PE and PR. The chain shows open interest and the volatility of B3.~~ Done.
2. Catalogue, generated reference and parsers for records, measured storage.
3. IN, TS and IR.
4. Dividends. ~~Intraday prices.~~ Done: candles of five minutes from the trades, job `intraday_prices`. Decisions, levels and ideas stay on daily prices.
5. Remaining files as records, with their API and admin page.
6. Comparison of the backtest, then the switch to the volatility of B3.
