# The exit of an idea, and why it may be entered

Status: built on 2026-12-30. Extends the card of every idea
(`docs/design/profit-live.md`, `docs/design/chat-ideas.md`).

A structure of several legs is hard to unwind by hand: each leg has its own
price, and the most it can earn exists only at one price on the expiry. The
card also said "Can enter now" without its reason.

## Simulation of the exit

`POST /api/v1/strategies/simulate` (`simulateExit`) values the legs of a
position on a day before, or at, its expiry. It saves nothing and needs the
market data feature, as the other prices do.

- **Request:** structure (for the fees), price of the share and day the legs
  were priced, day of the exit, expiry, and 1 to 8 legs. A leg carries its own
  expiry only when it is later.
- **Response:** the sessions to choose from, and at most 180 round prices
  around the share, each strike among them. Each has the value of every leg,
  the profit on the day, the profit at the expiry and the fees, per unit. The
  page moves the price without asking again; only another day asks.
- **Model:** each option keeps the volatility its price implies at the entry
  (Black-Scholes, as the engine). An exit at once at the same price gains
  nothing; on the expiry it is the result the card draws.
- **Leg without a volatility** (below its intrinsic value, for instance): it is
  named in `unpriced` and there are no points. No number is made up.
- **Fees:** before the expiry, those of trading the premiums twice; on the
  expiry, those of the exercise, which are far larger. The profits are before them.
- **Two expiries during the session:** the simulation reads the volatility of
  the later leg from its price in the book, and the drawing of the card from the
  close, so the two may differ a little at the expiry.

The page lists the legs in the order to unwind: what was sold is bought back
first, so that no option sold is left uncovered. The simulator opens on
request, and keeps the prices it was opened with until the reader takes the new
ones.

## Reason of the entry

`Outlook` gains an optional `evidence`: the conditions of the entry with their
values and limits, the checks and indicators of the chart, and what to watch.
It is stored inside the JSON of the `outlook` column. Suggestions made before
have none.

The conditions come from the same rules as the decision
(`chart.Analysis.Conditions`). A test over random histories proves that all are
met exactly when the chart enters.

**Price of the day.** A live idea reads the conditions at the last price of
Profit. The day may take an entry back, as when the price falls below the
20-day average in an uptrend; it never allows one, which needs a close. The
averages and the RSI stay those of the last session.

## Events, database

No event and no migration: the simulation changes nothing, and `evidence` is in
a column of a table that already forces row-level security.

## Acceptance

- Leaving at once at the price of the entry gives zero, before fees.
- On the expiry, the simulation gives the result of the position.
- It works with shares and with legs of a later expiry.
- A leg that cannot be priced is named, and no result is shown.
- The reason always agrees with the decision, also with a price of the day.
