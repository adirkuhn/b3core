# Watchlist ("Acompanhar")

Built on 2026-12-24. Every check runs at the end of the session, after the daily import. No intraday data is used.

## What a user does

- Watches up to 50 shares. Each share may carry a price to buy (`buy_below`) and a price to sell (`sell_above`).
- Follows the entry price of up to 10 structures on each share. The target is the net price per unit, negative for a credit.
- Chooses in Alerts what the watchlist tells: levels, setups and new ideas. Entries are always told.

## When it runs

1. The `signals` job stores every setup of the chart: Bollinger re-entry, early RSI breakout and RSI divergence.
   The Bollinger re-entry has no level and no status (`chart_signals_level_of_setup`).
2. The `watch` job is scheduled after the intraday import, at 22:00 São Paulo time. It runs in the ingest process,
   which cannot read tenant data, so it only waits until the `signals` and `scenarios` jobs succeeded for the session
   (`ErrNotPublished` retries it later) and then records `market.session.analysed` in the system tenant.
3. The worker consumes that event (`watch_checker`). It finds the tenants with a watchlist through the security definer
   function `watch_tenants()`, then checks each tenant in its own transaction.

## What is told

| Kind | When |
|---|---|
| `level_reached` | The daily low is at or below `buy_below`, or the high at or above `sell_above`. |
| `detected` / `confirmed` | A setup of a watched share was found, or confirmed, in the session. |
| `idea_new` | A structure suggested after the session that the session before did not suggest. Skipped when the session before has no ideas at all, so a gap in the scenarios does not flood the inbox. |
| `entry_reached` | The idea of a followed structure costs no more than the target. |

A notification is stored once: `notifications_once` is `UNIQUE NULLS NOT DISTINCT` over tenant, user, kind, ticker,
date, setup, direction, mark and structure, so a rerun adds nothing, and a breakout already told by the global rule
is not told twice. Telegram gets the message when the rule has Telegram on.

## API

- `GET /api/v1/watchlist`
- `PUT` and `DELETE /api/v1/watchlist/{ticker}`: 404 for an unknown share, 409 `WATCHLIST_FULL` past 50.
- `PUT` and `DELETE /api/v1/watchlist/{ticker}/entries/{structure}`: 404 when the share is not watched, 409 past 10.
- `GET /api/v1/signals?setup=` filters by setup.
- The alert rule gains `watch_levels`, `watch_setups` and `watch_ideas`. A rule may leave both directions off when a
  watchlist flag is on.

## Data

`watch_items` and `watch_entries` are tenant tables with forced RLS. The limits are checked under a per-user advisory
lock. Removing a share removes its entries.
