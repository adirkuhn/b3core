# Profit live: ideas, greeks, today's candle, intraday signals, minute history

Status: proposed on 2026-12-28. Builds on `docs/design/profit-rtd.md`.

The quotes of each user's Profit stay private to that user. None of this is
served by a market-data route: every read is under `/api/v1/realtime`, for the
user of the session or of a key of the user that is not of the realtime kind.
A quote counts only while fresh (15 minutes, same day in São Paulo).

## A. Ideas priced live

- `POST /api/v1/realtime/suggestions/{ticker}`: the ideas of the share, built
  by the same engine and rules as `POST /api/v1/assets/{ticker}/suggestions`,
  but with the spot at the last price of Profit and each leg at its live bid
  (sold) or ask (bought). Legs without a fresh quote keep the close and are
  marked `priced: close`.
- It is a preview: nothing is saved, so no event. Saving one goes through the
  existing `POST /api/v1/assets/{ticker}/strategies` with the legs shown.
- Response `LiveSuggestionList`: the items of `SuggestionList`, and for each
  leg `price`, `priced` (`profit` | `close`) and `quoted_at`. `as_of` is the
  oldest quote used. At most 50 items.
- 409 `NO_LIVE_QUOTE` when the share has no fresh quote.
- Limit: 6 a minute per user, since it runs the engine.
- Page: an "Ideias com preço do Profit" button on the Ideias tab, shown while
  the share is live.

## B. Greeks, IV and odds live in the chain

- `GET /api/v1/realtime/chain/{ticker}?expiry=`: for each option of the expiry
  with a fresh quote, the mid of the live bid and ask (or the last when one
  side is missing), the IV that explains it at the live spot, the greeks and
  the three probabilities (theoretical, historical, chart) shown separately.
- Response `LiveChain`: `spot`, `quoted_at`, `items[]` of `{ticker, mid,
  volatility, greeks, odds}`, at most 400.
- Computed on read with the pricing code of the server, nothing stored.
- Page: the chain asks it every 15 seconds with the quotes, and the IV and
  delta of the options Profit sent turn bold, like the prices.

## C. Today's candle on the chart

- No new route: the page has the quote of the share. While it is fresh and
  the daily bars stop before today, the chart draws today's candle from its
  open, high, low and last, outlined as not closed, and updates it with the
  quotes. The levels of the chart are not computed again from it.

## D. Intraday signals

- On `realtime.quotes.received`, a new consumer `signals_live_preview` takes
  the shares of the push that the user watches. It computes the RSI of the
  daily bars with today's last of Profit as the close, and checks the same
  early breakout rule as the daily scan.
- When a share crosses, it records `signals.breakout.previewed` and, unless
  the user had one for the share that day, a notification
  `alerts.notification.created` with source `profit` and the text "Prévia
  (não confirmada): ... pelo tempo real (Profit), HH:MM". The close confirms
  it or not, as today.
- New table `signal_previews` (tenant, user, ticker, day, kind, rsi, price,
  at), forced RLS with an isolation test, one per user, share, day and kind.
- `GET /api/v1/realtime/signals`: the previews of today of the user, at most
  50. The Sinais page shows them apart from the confirmed ones, labelled as
  previews.

## E. Minute history

- `GET /api/v1/realtime/quotes/{ticker}/stats`: over the minutes kept (up to
  two sessions): median and 90th percentile of the spread as a share of the
  mid, minutes with both sides, and for a share the intraday realized
  volatility of the minute closes.
- The chain shows the median spread of the options that have one, and the
  live ideas of A mark a leg whose median spread is over 10% of its mid as
  illiquid.
- Using the minutes in the backtest needs months of them, so it is left for
  later.

## Acceptance

1. No Profit quote is reachable by a market-data route or by another user;
   tests cover each new route and the new table.
2. A shows a different credit or debit from the close when Profit sent the
   legs, and says which legs kept the close.
3. B's IV and delta change with the quotes without reloading; the three
   odds stay separate.
4. C's candle appears only while the quote is fresh and is marked as open.
5. D notifies at most once per share, kind and day, labelled as a preview.
6. E's stats are bounded to the minutes kept and need no new storage.

## Order

C, B, A, E, D: from the cheapest, with no new route, to the one with a new
table and consumer.

## As built

- **C:** today's candle is moved with `update` on the drawn series, so the
  zoom stays; the levels of the chart are still those of the close.
- **B:** the live chain gives the mid, IV and Greeks, without odds: the three
  probabilities belong to a position, not to an option alone, and come with
  the live ideas of A. A share with no fresh last is `409 NO_LIVE_QUOTE`, an
  expiry it has no options in is `400 INVALID_PARAMETER`. The page asks it
  every 15 seconds only while the options tab is open and the share is live.
- **A:** `POST /api/v1/realtime/suggestions/{ticker}` runs the engine on the
  chain of the last session with the share at its last of Profit and the
  options Profit sent at the mid of their book (their IV and Greeks at the
  live spot), then prices each leg at the book: the ask bought, the bid sold,
  the share at its last. `priced` tells, leg by leg, `profit` or `close`. The
  probabilities are those at the mids. The chart reading and the expiries are
  of the last session. Six a minute per user; nothing is stored, and the
  historical odds are read from the user's history without writing.
- **E:** one read per share instead of one per option:
  `GET /api/v1/realtime/stats/{ticker}` gives the realized volatility of the
  share (squared moves between its minutes within each session, the mean
  session as the variance of a day, at least 30 moves) and, computed in SQL,
  the median and 90th percentile spread of each option over the minutes it
  had both sides. The chain tells the median spread under each ticker and
  marks those over 10% of the mid; the live ideas warn of such a leg. Since a
  minute is kept only when a price changed, the measures weigh changes, not
  time.
- **D:** no consumer or table of its own. The intraday check of the
  watchlist (`CheckLive`, already run on `realtime.quotes.received`) reads
  each watched share whose fresh quote has open, high, low and last as
  today's bar, on top of the last 250 daily bars, and asks the same early
  breakout rule as the scan whether today makes one. It needs the user's
  `watch_setups`. A hit is a notification of kind `previewed` (setup,
  direction, the level a close beyond would confirm, the last as price,
  source `profit`, the quote time), kept once a day per share and direction
  by the unique key of the notifications, so the RLS of that table and its
  isolation test cover it. Each new one records `chart.signal.previewed`
  (named after the other events of the chart) and goes to Telegram like the
  rest of the watchlist when the user asked for it. `GET
  /api/v1/realtime/signals` lists today's, at most 50; the Sinais page shows
  them above the scan, labelled not confirmed, and reads them again every 15
  seconds while shown.
