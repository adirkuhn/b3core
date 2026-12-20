# Phase 4: strategies, trade journal and terminal

Written and decided autonomously, as the user asked.

## Suggestions

A suggestion combines the regime of the chart, the IV Rank and the calendar after the last session. It uses the traded expiry closest to 21 business days, among those between 10 and 45, and only options with at least 5 trades that day.

| Regime | IV Rank low | Middle or unknown | High |
|---|---|---|---|
| Uptrend, bullish reversal | Bull call spread | Bull call spread, covered call | Bull put spread, covered call |
| Downtrend, bearish reversal | Bear put spread, collar | Bear put spread, collar | Bear call spread, collar |
| Range | Long straddle, if a Copom meeting comes before the expiry | Iron condor, covered call (both need a known rank) | Iron condor, covered call |

Low is below 1/3 and high from 2/3 on. Strikes are chosen by delta. Maximum profit, maximum loss and break-even prices come from one payoff function that works for any set of legs. A structure whose prices allow no profit or no loss is dropped, because its closing prices do not belong together.

**Levels** refer to the price of the share. For a trend the stop is the support or two ATR away, whichever is closer, and the target is twice as far as the stop. A condor targets the zone between its sold strikes and stops at its break-even prices.

## Three probabilities

They are stored, returned and shown apart, and never combined.

- `prob_chart`: the share of chart checks that support the regime.
- `prob_theoretical`: the chance of any profit at expiry under the log-normal distribution with the volatility at the money and the Selic rate.
- `prob_historical`: the share of winners among settled scenarios and the closed trades of the user, with the number of cases. It looks at the same asset, structure, regime, IV bracket and season. With fewer than 20 cases it drops the season, then the asset, and says so. With fewer than 20 after that it is absent.

**Scenarios** are what the engine would have suggested after each past session. The job `scenarios` creates them for every session that has none, with only the data known on that day, and settles them with the closing price at expiry. They belong to no tenant. Two limits to know: scenarios of consecutive days overlap, so they are not independent cases, and a share with a split before the expiry is left out.

## Journal

Suggestions and trades belong to one user of one tenant. RLS separates tenants and every query also filters by user. A suggestion is open, executed or ignored. Executing one creates a trade with the real net price, quantity and day. Closing it records the net price, the day and the reason: target, stop, expiry or manual.

Prices of a position are net per unit. A positive price is paid and a negative one is received, so the result is always `(exit - entry) * quantity`. Costs and taxes are not included.

## Contracts

`POST /api/v1/assets/{ticker}/suggestions` (repeating it on the same day returns the same suggestions), `GET /api/v1/suggestions`, `GET /api/v1/suggestions/{id}`, `POST .../{id}/ignore`, `POST .../{id}/trade`, `GET /api/v1/trades`, `GET /api/v1/trades/{id}`, `POST .../{id}/close`, `GET /api/v1/trades/summary`.

## Events

`strategy.suggestion.created`, `strategy.suggestion.ignored`, `journal.trade.opened`, `journal.trade.closed`, `strategy.scenarios.updated`.

## Terminal

Market search, an asset page with candles, averages and the levels of the chosen suggestion, the option chain with Greeks, and the journal.

## Build order

1. Payoff, structures and levels (pure domain).
2. Scenarios, suggestions and trades with their tables.
3. API.
4. Terminal.
5. AppSec review.
