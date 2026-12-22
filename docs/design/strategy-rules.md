# Strategy rules, setups and returns

The first batch of ideas collected from options courses: rules for debit spreads, the Bollinger re-entry setup, the rate trade, and the returns of every idea against its capital and the CDI.

## Debit spreads

Bull call spreads and bear put spreads follow these rules:

- **Expiry:** the first expiry at least `strategy.debit_min_sessions` sessions away (30 by default), up to 60. Debit spreads lose value slowly that far from the expiry. Other structures keep the expiry closest to 21 sessions.
- **Cost:** at most `strategy.max_debit_share` of the distance between the strikes (a quarter by default, which leaves three to gain for one to lose). Of the spreads within that share, the engine takes the one bought nearest to the money, which follows the share soonest, and then the narrowest. Options with a delta below 0.15 are left out. When no spread qualifies, there is no suggestion.
- **Plan:**
  - pay at most `max_cost`
  - take the profit at twice the cost (`take_profit`)
  - sell half at 1.5 times the cost (`partial_at`), which pays back the cost of the whole position
  - unwind 5 sessions before the expiry (`exit_by`)

## Bollinger re-entry ("fechou fora, fechou dentro")

A session closes outside a Bollinger band (20 sessions, 2 deviations), and the next closes back inside it with a strong candle:

- the body is at least half of the range, in the direction of the turn
- the range is at most two average true ranges of the 14 sessions before (a bigger candle has already run most of the move)

The chart analysis lists the last 10 setups (`setups`), and the daily chart marks them. When the setup completed on the session of the suggestions, the engine adds the debit spread in its direction, even against the regime, with `plan.trigger = bollinger_reentry`.

## Rate trade ("operação de taxa")

Buy the share and sell a call in the money, to earn a rate to the expiry:

- yield = (strike + premium − spot) / (spot − premium)
- break-even = spot − premium
- protection = premium / spot

Among the liquid calls in the money that yield at least `strategy.rate_min_yield` (2% by default), the engine takes the one that protects the most. It is suggested in uptrends and sideways markets, never in downtrends. The stop is the break-even and the target the strike.

## Returns

Every suggestion and every strategy built by hand has `returns` when its profit has a limit:

- **capital:** the net price paid or, when more, the most that can be lost (the margin of a credit spread)
- **max:** the largest profit against the capital
- **per_year:** max compounded over a year, absent when that is too big to be a number. The card shows it only for rate trades: a short option trade compounded over a year gives figures that mean nothing.
- **cdi_period:** what the CDI earns over the sessions to the expiry. The Selic stands in for it.
- **cdi_share:** max as a multiple of cdi_period

The card also takes a risk per trade in reais, which is not stored, and shows how many lots of 100 units fit within it.

## Contract and storage

- `Structure` gains `rate_trade`. `Suggestion` gains optional `plan` and `returns`. `StrategyEvaluation` gains `returns`. `ChartAnalysis` gains `setups`.
- `suggestions` gains nullable `plan` and `returns` JSON columns. The table already forces row-level security, and suggestions made before have neither.
- No new events. The admin settings are global, like the chart thresholds.
