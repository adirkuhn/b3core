# Profit focus: the open asset live, the rest in turns

Status: built on 2026-12-29. Builds on `docs/design/profit-rtd.md` and
`docs/design/profit-live.md`.

What weighs on Profit is how many topics are subscribed at once, not how
often the collector sends: RTD hands every change as it happens. What weighs on
b3core is how often it is sent and computed. So the collector follows three
groups, each at its own pace, and never more than 2000 tickers at once.

| Group | Subscribed | Pushed | At most |
|---|---|---|---|
| Fixed: shares of the watchlist, legs of the ideas followed and of the open trades, monthly options up to 8 weeks, 10 strikes each side | always | every 5 minutes, what changed | 1400 |
| Weekly options up to 8 weeks, 10 strikes each side | in turns of 200 | once a round, every 1 to 15 minutes | 200 at once |
| Focus: the shares open in the page and their chain up to 8 weeks, weeklies included, strikes within 20% of the spot | while open | every 5 seconds | 3 shares, 400 options |

The quotes of each user's Profit stay private to that user, as before: every
route is under `/api/v1/realtime`.

## Freshness of a quote

A quote priced the watchlist, the chain and the ideas for 15 minutes. A weekly
seen once a round of up to 15 minutes would go stale between rounds, so each
quote carries how long it stays fresh.

- `POST /api/v1/realtime/quotes`: each quote takes an optional `fresh_for`, in
  seconds, from 60 to 1200. Without it a quote is fresh for 15 minutes. The
  collector sends the round of the weeklies plus 5 minutes.
- `RealtimeQuote` gains `fresh_until`, so the page tells a fresh quote the
  same way as the server. A quote is still fresh only on the day it was read
  in São Paulo.
- `realtime_quotes` and `realtime_quote_minutes` gain `fresh_for` (seconds,
  NULL for the default).

## Limits

- A collector follows at most 2000 tickers (`MaxTickers`), and the fixed group
  at most 1400: past that, the farthest monthly expiries go first.
- b3core stores at most 4000 tickers of a user (`MaxStored`), so that a round
  of weeklies fits and a key still cannot fill the database. The retention of
  realtime data prunes the rest as today.
- A key of the realtime kind sends at most 30 pushes a minute (was 8): 12 of
  the focus, the batches of a round of weeklies and the fixed group.

## Lists

- `GET /api/v1/realtime/tickers?chain=`: keeps `tickers` and `options` (the
  fixed group, now monthlies up to 8 weeks) and adds `weekly`, at most 2000.
  A collector of before reads only the first two and keeps working.
- `PUT /api/v1/realtime/focus/{ticker}`: the page of a share, with the session
  of the user, every 30 seconds while shown. 204. The focus lasts 90 seconds,
  so closing the tab ends it. A user has at most 3 shares in focus: a fourth
  replaces the oldest. 400 for an option or a bad ticker. A key of the
  realtime kind cannot call it.
- `GET /api/v1/realtime/focus`: the collector, every 5 seconds. `{ shares,
  options }`, the shares in focus now and, nearest expiry and strike first,
  their options up to 8 weeks within 20% of the spot of the last session, at
  most 400 in all.
- A push takes the quotes of the shares in focus and of their options even
  when the share is not in the watchlist.

## Ideas

- `POST /api/v1/realtime/suggestions/{ticker}`: as before, but its result is
  kept for the user and share for 30 seconds: a second call in that time
  answers the one kept, priced again. The limit of 6 a minute stays.
- `GET /api/v1/realtime/ideas/{ticker}`: the ideas kept of the last call,
  their legs priced again at the book of Profit now and the spot at its last
  price. The probabilities are those of the last call, at most a minute old.
  404 `NO_LIVE_IDEAS` when none is kept (kept for 10 minutes), 409
  `NO_LIVE_QUOTE` when the share has no fresh quote.
- The page calls the POST once a minute on the Ideias tab while the share is
  live, and the GET every 5 seconds in between.
- The ideas are kept in the memory of the API process: a restart forgets them
  and the next POST builds them again.

## Page

- While the share has a fresh quote of Profit, the page reads the quotes, the
  chain and the ideas every 5 seconds; otherwise every 15 seconds, with the
  delayed label as today.
- It marks the focus at once and every 30 seconds while the tab is shown.

## Database

- New table `realtime_focus` (tenant, user, ticker, until), forced RLS and an
  isolation test, one row per user and share.
- No domain event: the focus is the presence of an open page and changes
  nothing of the business, like a session's last use.

## Collector

- `--weekly-every 5m` (from 1m to 15m): the round of the weeklies. A round
  subscribes 200 weeklies, waits 10 seconds for their values, pushes them with
  `fresh_for` of the round plus 5 minutes, then the next 200.
- It reads the focus every 5 seconds and pushes the quotes of the focus every
  5 seconds, the fixed group every 5 minutes.

## Acceptance

- With BOVA11 open, the collector pushes BOVA11 and its chain every 5 seconds
  and the rest every 5 minutes.
- On closing the tab, the chain of the focus leaves the collector within 90
  seconds.
- The page shows a new price and Greeks every 5 seconds, and the ideas are
  built again by themselves every minute.
- The collector never follows more than 2000 tickers at once.
