# Strategy rules, setups and returns

The ideas collected from options courses. The first batch: rules for debit spreads, the Bollinger re-entry setup, the rate trade, and the returns of every idea against its capital and the CDI. The second batch: IV Rank and IV Percentile decide whether options are bought or sold, and the Boi (call backspread). The third batch: eleven more structures that use one expiry.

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

## Cheap and rich options (batch 2)

- **IV Percentile:** the share of the earlier sessions of the window (the last 252) whose at-the-money volatility was lower than today's. One spike in the window lowers the IV Rank of every later session but barely moves the percentile.
- **Reading:** options are cheap while the IV Rank is below `strategy.cheap_iv_rank` (25%) **and** the IV Percentile below `strategy.cheap_iv_percentile` (30%); rich while both are at least `strategy.rich_iv_rank` and `strategy.rich_iv_percentile` (50%); fair otherwise; unknown without a history. Cheap stays below 50% and rich from 50%, so that no reading is both. The reading is the `iv_bracket` of a suggestion (`low`, `middle`, `high`, `unknown`) and the `iv_reading` of an analysis (`cheap`, `fair`, `rich`, `unknown`).
- **Ideas:** options are bought (bull call and bear put spreads, long straddle, Boi) only while cheap, and sold (bull put and bear call spreads, iron condor, covered call) only while rich. Fair and unknown keep to the collar and the rate trade. A Bollinger re-entry calls for a debit spread only while options are cheap.
- Scenarios made before this batch keep the bracket of the earlier rule, thirds of the IV Rank, so the historical rates mix both until the old scenarios expire from the window.

## Boi (call backspread)

- **When:** an uptrend or a bullish reversal while options are cheap, at the expiry of the debit spreads (at least 30 sessions away).
- **Legs:** sell one call near the money (delta about 0.55) and buy two above it (delta about 0.27). Its cost is whatever the chain gives, a credit or a debit, and the card says which. A higher call priced as much as the lower one tells trades at different times, and no Boi is made from it.
- **Plan:** unwind 10 sessions before the expiry. `danger` is the strike of the calls bought, where the position loses most at the expiry (the valley); the payoff marks it. The profit has no limit, so there are no `returns`; `profit_at_target` says what one unit earns at the expiry at the target.

## More structures (batch 3)

All use one expiry and the rule of batch 2: those that buy options are suggested only while options are cheap, those that sell them only while they are rich. A gap is at least 1% of the price between two strikes of a structure. Each is unwound 5 sessions before the expiry, so that no leg is exercised alone.

| Structure | Legs | Money rule | When |
|---|---|---|---|
| SIGO | sell a put near the money; buy n calls above it (delta 0.40), sell n calls a gap higher | n is what the put premium pays for, at most 10: zero cost or a credit | uptrend, rich |
| Broken wing with puts | buy a put (delta about 0.5), sell two 4% lower, buy one lower by at least half of that and less than all of it | a debit within `strategy.max_debit_share` of the upper width; the loss is at most the cost, also on a crash | downtrend, cheap, debit expiry |
| Equity butterfly | hold the share, sell two calls above it (delta 0.40), buy one a gap higher | the credit exceeds the distance between the calls, so a rally costs nothing beyond the shares | range, rich |
| Covered strangle | hold the share, sell a call (delta 0.30) above and a put (delta 0.30) below | none | uptrend, rich |
| Covered straddle | hold the share, sell a call and a put at the money | none | range, rich |
| Slide | buy the first put in the money, sell the next a gap lower, sell a third at or below the support | a credit | uptrend, rich |
| Monster Slide | sell a call (delta 0.45), buy 10 calls within 5% above it, sell 10 a gap higher, buy a far call (delta 0.03) | a credit; the nearest spreads that give it. Its target must be past the valley, like the Boi's; the valley is the plan's `danger` | uptrend, cheap |
| Leveraged fence | sell a call in the money (delta 0.60), buy 10 puts within 5% below it, sell 10 a gap lower, buy a far call | a credit; its target must earn | downtrend, cheap |
| Hexabox | a put slide below and a call slide above (buy the call just in the money, sell one a gap higher, sell one at or above the resistance), and a far call | none: each side gains where the other loses | range, rich |
| Vertical booster | hold the share, buy the lowest call in the money and sell two near the money (delta 0.45) | the options cost at most `strategy.max_debit_share` of the distance between their strikes | uptrend, rich |
| Reverse booster | sell two puts at the money, buy the highest put above them that the two pay for | zero cost or a credit | uptrend, rich |

Differences from the videos, so that no suggestion can lose without limit:

- The Hexabox's call slide sells a call above another without cover, so a far call is bought against a rally.
- The leveraged fence's video shows no cover for its call sold; it gets the same far call as the Monster Slide.

The structures with two expiries follow below.

## Two expiries (batch 4)

Options of the near expiry (the usual menu) are sold against options of a later one: the expiry closest to 21 sessions after the near one, at least 10 and at most 130 later. A leg of the later expiry carries `Later` (its expiry, the years it still has at the near expiry, its implied volatility and the rate). At the near expiry it is valued with Black-Scholes, not at its intrinsic value, so the result is curved between strikes: maximum, minimum and break-evens are measured on a grid of 800 prices up to three times the highest strike, and break-evens are refined by bisection. The API sends such a suggestion's result as `payoff` points (161 plus the strikes), which the card draws and labels as estimated; each later leg has its `expiry`.

| Structure | Legs | Money rule |
|---|---|---|
| Diagonal booster | hold the share; sell 2 near calls at the money; buy 1 later call at least a gap lower | the options cost at most `strategy.max_debit_share` of the distance between strikes |
| Horizontal booster with calls | hold the share; sell 2 near calls at the money; buy 1 later call at the same strike | a credit for the options |
| Horizontal booster with puts | sell 2 near puts at the money; buy 1 later put at the same strike | a credit |
| Reverse diagonal booster | sell 2 near puts at the money; buy the deepest later put at least a gap higher that they pay for | zero cost or a credit |
| Time slide | buy the first later put in the money; sell the next near put a gap lower and another at or below the support | a debit of at most `strategy.max_debit_share` of the distance from the put bought to the lowest |
| Slide Leão | buy the first later put in the money, sell the next later put a gap lower; sell a near put a gap below that and the price, at or below the support | zero cost or a credit |

A horizontal booster uses the strike nearest to the money (delta within 0.12 of one half) that trades in both expiries.

When, as the user chose on 2026-12-23 after the videos: only while options are rich, since the near legs are sold (textbooks buy calendars while volatility is cheap, for their vega). And only at a level: the call versions (diagonal and horizontal with calls) within one ATR of the resistance or the call wall, the put versions within one ATR of the support or the put wall. Uptrend: diagonal, reverse diagonal, time slide, Slide Leão. Range: both horizontals. Each is unwound 5 sessions before the near expiry.

## RSI setups (IFR)

Two setups read the RSI of 14 sessions, whose swings are found like those of the price, 5 sessions on each side.

- **Early breakout** (`rsi_early_breakout`, "rompimento antecipado"): the RSI closes more than a point through the line of its last two falling swing highs, the first at 60 or more, or its last two rising swing lows, the first at 40 or less, 5 to 60 sessions apart, and to the right side of 50. The price must still be short of the highest high, or lowest low, since the first swing: the RSI breaks before the price. Each line fires once.
- **Divergence** (`rsi_divergence`): a higher swing high of the price with an RSI lower by more than a point, from above 50, or a lower swing low with a higher RSI, from below 50, 5 to 60 sessions apart. It is known 5 sessions after the second swing, while the price is still on the near side of the extreme between the two swings.

Both carry `level`, the price whose close beyond confirms them, `status`, whether such a close followed within 10 sessions, and `rsi_line`, which the RSI pane draws dashed.

In the suggestions a divergence turns at a level like a re-entry. An early breakout follows the move through a level, so it counts within an ATR of the resistance or the call wall when bullish and of the support or the put wall when bearish. Of several setups on the session, the first at its level calls for the spread.

On one year of 60 liquid shares locally, with overlapping windows, the share of setups whose close 10 sessions later had moved their way was: early breakout 59% bullish and 53% bearish, divergence 68% bullish and 52% bearish, against 50% for any session. The sample is small; the setups are context, not a verdict.

## Gamma levels and the location of a setup

`market.GammaOf` reads the open options of the last session, of every expiry, leaving out those without open interest or implied volatility:

- **Call wall:** the strike at or above the price with the most open calls (any strike when none is above). **Put wall:** at or below, with the most open puts. Walls count contracts, not gamma: near the money calls and puts both pile up, and the gamma of options about to expire swamps every other strike there.
- **Net exposure:** open interest × gamma × price² × 1% per option, positive for calls and negative for puts (the usual convention: dealers bought the calls and sold the puts). Positive at the price means containment, negative means acceleration.
- **Gamma flip:** the price nearest to the spot, within 20%, where the net exposure changes sign, linear between steps of 0.25%.
- **Max pain:** for the nearest expiry with open contracts, the strike at which holders would receive least.

`GET /api/v1/assets/{ticker}/gamma` serves them; the asset page shows them in a panel and draws the walls and the flip on the daily chart while no idea is chosen.

Context, location, target, trigger: a Bollinger re-entry now calls for a debit spread only within one ATR of a level it can turn at. For a bullish setup that is the support or the put wall; for a bearish one, the resistance or the call wall. Elsewhere it is noise in the middle of a range.

## Price history of a strategy

The builder draws the strategy like a custom symbol: the net price of one unit in each past session, from the stored closes of its legs (`POST /api/v1/assets/{ticker}/strategies/history`). It starts at the first session in which every option leg had traded, a leg that did not trade keeps its last close, and a share leg takes the close of the asset. Nothing is saved. A unit is the legs divided by their greatest common quantity, as when a strategy is saved.

## Fair volatility, more expiries and the ideas of the market

Most shares sit in the middle volatility bracket, where the engine used to offer one or two structures. Now:

- **Uptrend or bullish reversal, fair volatility:** bull call spread, bull put spread, covered call, collar, rate trade.
- **Downtrend or bearish reversal, fair volatility:** bear put spread, bear call spread, collar.
- **Range, fair volatility:** equity butterfly, time slide, covered call, rate trade. With cheap options and no Copom
  meeting before the expiry: equity butterfly, time slide, rate trade.

`strategy.Consider` returns the ideas and the structures left out, with the reason of the last expiry tried:
`no_expiry`, `not_at_level`, `no_strikes`, `implausible` or `target_in_valley`. A structure without the strikes or
prices it needs is tried on up to three expiries, from the closest to the typical one; a target in the valley stops
there, because a later expiry does not make the move bigger. The delta tolerance is 0.15 (was 0.12). The 25% cap on
a debit spread stays: it is a setting of the Admin Console.

The scenarios job keeps the whole idea (levels, plan, returns and both probabilities) and runs the newest session
first, so a backfill does not delay it. `GET /api/v1/ideas` lists the ideas of the latest session for every share
with options, the most likely to profit in theory first and rate trades last, filtered by structure or ticker. They
have no historical rate and belong to nobody: opening the asset creates the user's own suggestions. The event
`strategy.scenarios.updated` counts the structures left out, as `structure:reason`, to tune the limits.

## Every combination, every expiry and the signals in every bracket

- **Score.** A candidate scores its expected profit at expiry over its maximum loss, under the log-normal distribution of the share at its own (historical) volatility. Options priced above that volatility score as sold, below it as bought. Differences under 1% of the maximum loss count as ties, which the strike nearest the money wins.
- **Strikes.** Credit spreads try every option sold with a delta from 0.15 to 0.45 (0.10 to 0.30 for each side of an iron condor) against every option further out with a delta of at least 0.05. Debit spreads try every pair within the debit cap. The best score wins. The other structures keep their delta targets.
- **Expiries.** Every expiry of the window is tried, up to six, which reaches the next month's. Expiries compare by score per year; another one replaces the expiry closest to the typical one only when it scores at least 5% of the maximum loss a year better.
- **Stale closes.** The search for the best price would take closes of different hours: a put whose last trade came before a fall, sold against one that traded after it, looks like a large edge (on PETR4, a credit of 90% of the width). A vertical is kept only when its net price is within 25% and a cent of the model's, with both options at their mean volatility.
- **Setups.** A setup adds a spread in its direction at every volatility: bought while options are cheap, sold while they are rich, both at a fair volatility. In a range at its support a bull put spread is added, at its resistance a bear call spread, while options are fair or rich; buying a spread there still needs a setup.
- **More structures.** A put backspread (one put sold near the money, two bought below) while options are cheap in a downtrend, only when its target is past the valley, like the Boi. A fence (the share, a put bought near the money, a put sold below it and a call sold above) in a downtrend at a fair or rich volatility. An iron condor at a fair volatility in a range.

## THL and its mesh

- **THL** (trava horizontal de linha): buy a call 80 to 130 sessions away (four to six months) and sell the call of the month at the same strike, the strike nearest the price. In a range, at a fair or rich volatility.
- **Mesh** (malha): three THLs, at the money and at the strikes nearest one standard deviation of the month below and above (`spot·e^(±σ√t)`). It earns over a wider range of prices than one THL.
- **Financed**: at the money (`thl_straddle`) also sells the put of the month at the strike; out of the money (`thl_strangle`) sells a put and a call with a delta of 0.30, the long call at the call's strike. The puts sold pay for part of the long call. In an uptrend, or in a range at its support, at a fair or rich volatility.
- **Plan**: `roll` is set. At each near expiry the call of the next month is sold at the same strike while the price stays within two standard deviations of the month (`target_lower` to `target_upper`, log-normal). The stops are the break-evens at the near expiry.
- Every leg needs five trades in the session, as elsewhere. On B3 that leaves the long expiry to the most traded shares, so most assets get no THL; they are rejected with `no_expiry`.

## Puts and calls sold by the quality of the company

- **`short_put`**: a put of delta 0.16, 21 to 42 sessions away (31 at best, about 45 days), on a company that passes two thirds or more of the screener's criteria that apply (at least four), outside a downtrend or bearish reversal.
- **`protected_short_call`**: a call of delta 0.16 sold and one of delta 0.05 bought, on a company that passes a third or fewer, outside an uptrend or bullish reversal. A naked call has no limit to its loss, which the engine never suggests.
- Both at a fair or rich volatility. The plan buys the options back at 35% of the credit (`buy_back`, 65% earned) or leaves on the last session at least 21 days before the expiry.
- The capital of a put is the cash to buy the share at the strike less the credit. The margin of B3 is lower and depends on the broker, so it is not shown.
- **Off by default** (`strategy.short_premium`). On the local history (198 assets, December 2025 to December 2026, entered once a week, every company rated good), the put won 66% of 1,924 entries but lost 1.26% of the capital on average (median +0.49%, 5th percentile −12%); held to the expiry it lost 2.16%. The protected call won 81% of 984 and earned 1.94% (held, −2.23%). The rating of the company, which should make the difference, is not in the local data: run the backtest over the history in production before turning it on.
- The rating is today's, also in a backtest of past sessions.

## Backtest over the history

`GET /api/v1/assets/{ticker}/backtest/history?structure=` runs the engine, with today's rules, on a session of each week of the stored options of the asset, and follows the ideas of the structure as the backtest of a past session does. Nothing is stored and no event is recorded.

- Every fifth session from the newest back to the first with options; a longer history takes a larger step, so that at most 250 sessions are analysed, spread over all of it. The last session has none after it and is left out.
- Four sessions are analysed at once. A user may ask for six a minute.
- The structures turned off by a setting still run: the backtest is how to decide.
- The tally leaves out the runs still open, and counts the wins, the returns of the capital and holding to the expiry.
- Weeks overlap, so the runs are not independent.
- Every idea, of the asset page and of the market, has the button. The asset page also takes any structure.

## Contract and storage

- Batch 4: `Structure` gains the six two-expiry names; `Leg` gains `expiry` and `Suggestion` gains `payoff`. `Suggestion.legs` allows eight, since the Hexabox has seven.
- Batch 3: `Structure` gains the eleven names above. Each has a name and an explanation on the card, in both languages.
- Batch 2: `VolatilityRank` gains `percentile`, `Analysis` gains `iv_reading`, `Structure` gains `call_backspread`, `Plan` gains `danger` and `profit_at_target` (stored in the plan JSON column, so no migration). Four settings in the strategy group set the thresholds.

- `Structure` gains `rate_trade`. `Suggestion` gains optional `plan` and `returns`. `StrategyEvaluation` gains `returns`. `ChartAnalysis` gains `setups`.
- `suggestions` gains nullable `plan` and `returns` JSON columns. The table already forces row-level security, and suggestions made before have neither.
- No new events. The admin settings are global, like the chart thresholds.

## Backtest of a past session

`GET /api/v1/assets/{ticker}/backtest?date=` runs the engine, with today's rules, on the last session up to the date and follows each idea on the stored closes of the sessions after it. Nothing is stored and no event is recorded.

- The entry is the idea's own price on that session. Each later session uses the closes of its legs: a leg that did not trade keeps its last close.
- The idea leaves at the first of these, checked in order on each session:
  1. The stop.
  2. A target that has no stop beyond it on the same side and lies beyond the entry. A range's targets are bounds, and a rate trade's strike is a price to stay above.
  3. The take profit.
  4. The last session of the plan.
  5. The expiry, where the idea is worth its payoff. A later leg is valued with Black-Scholes, as the engine values it.
- Holding to the expiry is shown apart. Results are per unit and as a share of the capital: the price paid or, when more, what can be lost.
- Prices are not adjusted, so the sessions stop before a split or similar event, and `until` names its day.
- Not modelled: fees, slippage, taxes, and intraday touches of the levels.
- A backtest over the history is above.
