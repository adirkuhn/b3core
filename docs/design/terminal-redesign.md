# Redesign of the terminal

**Status: built. See Progress.**

## What is wrong

| Problem | Cause |
|---|---|
| The first page shows assets that almost nobody trades | The list is ordered by ticker, so it starts with A1AP34 |
| No page says how much a price moved | The API returns no daily change |
| Eleven links of equal weight at the top | Trading and administration share one menu |
| Ideas hide behind a button, and the options are below the edge of the screen | The asset page is one long column |
| Suggestions and Journal are empty pages | Nothing is calculated until somebody asks, one asset at a time |
| Terms such as "SMA20 beyond SMA50" explain nothing | The page prints the names of the internal checks |
| Much scrolling and little information | Spacing of a text page instead of a work tool |

## Proposal

- **One screen for the work.** Assets on the left, chart and options in the middle, ideas on the right. Choosing an asset changes everything at once.
- **Chart and strikes share one price axis.** Open interest stands beside the chart at the height of its strike, so it is visible where contracts gather around the price. This needs the PR file of [phase 6](phase-6.md).
- **Assets by turnover**, with price, daily change and a small chart. Other orders: gains, losses, cheapest volatility.
- **A sentence instead of indicator names:** "In a downtrend, between support at 38.73 and resistance at 44.87. Options are cheap compared with the last 96 sessions." The numbers stay under Details.
- **Ideas show a picture of the result**, the most you gain and lose in reais, and two buttons. They are calculated for the 30 most traded assets after each import, so the page Ideas is never empty without a reason.
- **Three places:** Market, Ideas, Journal. Administration moves to its own area with its own menu.
- **Keyboard:** `/` finds an asset.
- Colours, typeface, dark mode and contrast stay. They were checked for colour blindness.

## Contract

`GET /api/v1/assets` gets `sort` (`ticker`, `turnover`, `gain`, `loss`; `ticker` stays the default) and returns `change` and `closes`, the last 30 closing prices. The cursor belongs to its order, and a cursor of another order gets `400`. No other endpoint changes.

## Acceptance criteria

1. The first page opens the most traded share with chart, options and ideas, without another click.
2. At 1440 by 900 the chart, the ideas and the start of the options are visible without scrolling.
3. A user who is no platform admin sees no administration.
4. Everything works with the keyboard, at a width of 390, and in light and dark.

## Progress

- Built: the asset list contract, the workspace (list, chart with open interest per strike, options, ideas), the sentence, the menu with administration apart, and `/` search. Checked at 1440 by 900, at 390 wide, and in light and dark.
- Search ranks the ticker typed first. The API orders matches by ticker, so the page asks for 20 and ranks them.
- Left out: the order by cheapest volatility. The IV Rank is computed in Go when it is read, so sorting by it needs it stored at import.
- Next: ideas calculated for the 30 most traded assets after each import, so that criterion 1 holds without a click. Until then the ideas column has a button.

## Revision after review (2026-12-21)

**Status: proposal. No code before the user approves it.**

The user rejected the three columns. They asked for one column with the filters on top, a look that mixes an options platform, a charting tool and a terminal, and these missing things: readable text, clear entries, the money paid or received, a payoff graph, target and profit, chart details and trend, support, resistance and patterns drawn on the chart, other time frames, a decision to enter or wait, and a strategy of their own.

### Layout

```
header:  b3core  Market Ideas Journal   [find /]             Admin Account
filters: [Most traded|Gains|Losses] [Shares|Funds|BDRs]  PETR4 40.69 +1.5% | VALE3 ... (strip, scrolls)
asset:   PETR4 PETROBRAS PN   40.69 +1.5%           [ WAIT: enter above 41.20 ]
         Downtrend since 14 Oct. Support 38.73, resistance 44.87. Options cheap (IV Rank 12%).
chart:   [1D 1W 1M] [3M 6M 1Y 2Y]  [SMA20 SMA50 Bollinger Volume RSI]       full width
         candles + support/resistance lines + swing highs/lows + pattern marks + open interest
tabs:    Ideas | Build a strategy | Options | Details
```

Text is never smaller than 13 px and is never cut off. Names and labels wrap instead.

### What each part shows

- **Enter or wait.** One decision per asset with its reason and the price that changes it, such as "Wait: a downtrend; enter a bullish idea only above 41.20, the 20-day average". The decision comes from the regime, the price against the 20-day average and the support or resistance, and the RSI. It is a rule in `domain/chart`, tested, and never one number that merges the three probabilities.
- **Chart.**
  - Daily, weekly and monthly candles, and ranges of 3 months to 2 years.
  - Support and resistance as labelled lines.
  - The swing highs and lows they come from.
  - The trend line of the regime.
  - Every recognised candle pattern marked at its session with its name.
  - Indicators toggled on and off. RSI goes in its own small pane under the chart, never on a second axis.
- **Ideas.** Each idea shows:
  - The structure.
  - The legs with a plain verb ("Buy 100 PETRM444 at 1.47").
  - The total in reais ("You pay R$ 78.00 for 100" or "You receive R$ 54.00").
  - Largest profit and loss in reais, the break-even.
  - The target, the stop and the entry, also drawn on the chart.
  - A payoff graph at expiry, and the three probabilities apart.
- **Build a strategy.**
  - Pick options from the chain, or a share, and choose buy or sell and the quantity.
  - The payoff graph, the money paid or received, the largest profit and loss, the break-evens and the Greeks update while you edit.
  - It can be recorded in the Journal as a trade.
- **Options.** The chain is wide, with readable columns; the open interest is also beside the chart.

### Contract

- `GET /api/v1/assets/{ticker}/bars` gets `interval` (`day`, `week`, `month`; default `day`). Weeks and months are built from the daily bars in the database.
- `GET /api/v1/assets/{ticker}/analysis` gains:
  - `pivots`: swing highs and lows with date and price.
  - `patterns`: each recognised candle pattern with date and name over the shown range.
  - `trend`: the start and end points of the regime.
  - `decision`: `enter`, `wait` or `avoid`, with the reason, the trigger price and the direction.
- `POST /api/v1/assets/{ticker}/strategies/evaluate`:
  - The request has 1 to 4 legs, each with side, an option ticker or the share, and a quantity in lots.
  - The response has the cost in reais, the largest profit and loss, the break-evens, the Greeks of the whole position, and the theoretical probability of a profit. The payoff points are drawn in the page from the legs.
  - It reads only the prices of the last session, saves nothing and records no event.
- The journal already records trades with legs, so it records custom strategies too. No new endpoint.

### Acceptance criteria

1. At 1440 by 900, the decision, the sentence and the whole chart are visible without scrolling, with the tab bar below them.
2. Every idea says the money paid or received for its quantity, its largest profit and loss in reais, its target and its stop, and shows its payoff graph.
3. Support, resistance, swing points, patterns and the levels of the chosen idea are drawn on the chart and named.
4. The time frame and the indicators change without leaving the page.
5. A strategy built by hand shows its payoff, cost and risk while it is edited, and can be recorded in the Journal.
6. No text is cut off or smaller than 13 px at 1440 and at 390 wide, in light and dark, and everything works with the keyboard.

## Three horizons (approved, 2026-12-21)

**Status: approved. Build order: horizons, zones and agreement; indicators and candle patterns; figures; screen; strategy builder.**

The user asked for trends, supports and resistances for the short, medium and long term, the most common indicators, candle patterns and chart figures marked on the chart, and a reading of whether the three horizons support each other. The chart must stop feeling cramped.

### Horizons

| Horizon | Bars | Window | Average | Swing points |
|---|---|---|---|---|
| Short | daily | last 60 sessions | EMA 21 | 3 sessions on each side |
| Medium | daily | last 250 sessions | SMA 50 | 5 sessions on each side |
| Long | weekly | last 104 weeks | SMA 200 days (40 weeks) | 3 weeks on each side |

For each horizon:
- **Trend:** up, down or sideways, from the slope of its average, the price against the average, and higher or lower swings. A trend line comes from the last two swings that agree.
- **Support and resistance zones:** swing points closer than half an ATR join into one zone. A zone's strength is the number of times the price turned there. Each horizon gives the nearest zone below and above the price.
- **Figures:** found in its swing points.

The long horizon needs 200 sessions, which the 2 years of history already cover.

### Indicators

These are the most used ones. Each can be switched on, and those with their own scale get their own pane, never a second axis.
- On the price: EMA 9 and 21, SMA 50 and 200, Bollinger bands (20, 2).
- In panes: volume with its 20-day average, RSI (14), MACD (12, 26, 9), Stochastic (14, 3), ADX with +DI and −DI (14), and OBV.

### Candle patterns

Doji, hammer, inverted hammer, hanging man, shooting star, bullish and bearish engulfing, bullish and bearish harami, piercing line, dark cloud cover, morning and evening star, three white soldiers, three black crows, and marubozu.

A pattern counts when it is at a swing point or support or resistance zone, or on the last session. Its name is written on the chart.

### Figures

Double top and double bottom, head and shoulders and its inverse, ascending, descending and symmetrical triangles, rectangles, and flags.

Each figure has:
- its points, drawn on the chart;
- the line that confirms it (such as the neckline);
- whether that line was broken;
- the target of the measured move.

### How the horizons agree

A table with one row per horizon: trend, price against the average, nearest support and resistance, and the last pattern or figure. Under it, a reading:
- **All three in one direction:** aligned. This is the strongest case.
- **Short against medium and long:** a pullback. The decision waits for the short trend to turn back.
- **Long against the other two:** a possible turn. This is the weakest case.
- **Shared levels:** a level that two or three horizons share (within 1%) is a strong zone, drawn thicker.

The enter-or-wait decision uses this reading, so it says which horizon it follows and which one disagrees.

### Chart space

- **Size:** the chart takes 70% of the screen height, with at least 480 px for the prices alone. Each indicator pane adds its own height and never takes it from the prices.
- **Readouts:** the open, high, low and close values float over the chart's corner instead of taking a row.
- **Levels:** one horizon at a time (Short, Medium, Long), or All. All shows only the nearest zone above and below for each horizon, so at most six lines. Their names stand at the left and never overlap.
- **Open contracts:** the column beside the chart can be hidden.

### Contract

- `GET /api/v1/assets/{ticker}/analysis` gains `horizons`: one entry each for `short`, `medium` and `long`, each with:
  - `trend` and its line;
  - `average`;
  - `zones`, each with low, high, strength and the dates of its touches;
  - `figures`, each with kind, points, confirming line, broken and target;
  - `patterns`.
- It also gains `agreement`: `aligned`, `pullback`, `turning` or `mixed`, with the shared levels.
- The decision gains the horizon it follows.
- The indicator series are computed in the page from the bars, because they are drawn and need no decision on the server. The page and the server share the definitions through tests on the same reference values.

### Acceptance criteria

1. Each horizon shows its trend, its nearest support and resistance and its last pattern or figure, in the chart and in the table.
2. The chart names every pattern and figure it marks, and draws a figure's confirming line and target.
3. Levels shared by horizons are drawn thicker and named as shared.
4. At 1440 by 900 the prices alone are at least 480 px high, and no two labels overlap.
5. Every detector has a test with synthetic bars, and every indicator a test against a published reference value.
6. Every indicator, pattern, figure and horizon has an "i" that explains what it measures and what its value says for this asset now, such as "RSI 41: neutral, nearer oversold than overbought". It opens on hover, focus and tap. The server gives each reading as a code, and the page writes the sentence.
7. Calendar counts of zero read as "today".
8. Every check of a regime, such as "beyond sma20", says what it tested and what it found for this asset ("The close, 40.69, is under the 20-day average, 41.03"), and the checks together end in one sentence on what they mean ("All four signs of a downtrend agree: the price is under its averages, the short average is under the long one and still falling").
9. The whole page is in Portuguese (pt-BR) and English, chosen by the browser and switchable in the header. Numbers, dates and money follow the language: 40,69 and R$ 78,00 in Portuguese. The API keeps codes and never sends sentences.

### Progress

1. **Horizons, zones and agreement:** built. The long horizon needs about 45 weeks, so it stays absent until the history covers them.
2. **Indicators and candle patterns:** built.
   - The analysis gains EMA 9 and 21, MACD and its signal, the stochastic K and D, OBV, and the volume with its 20-session average.
   - It also gains `readings`: one code per indicator for the "i" sentences, such as `rsi: bearish` or `obv: diverges_fall`.
   - All 17 candle patterns are recognised. Reversal patterns need a move of 5 sessions in the other direction, so the same shape is a hammer after a fall and a hanging man after a rise. A long body is 1.5 times the average body of the 10 sessions before it.
   - The page computes the series to draw in `web/src/lib/market/indicators.ts`. It tests the same values as the server.
   - Reference values: RSI against the StockCharts example. The others are against values derived by hand from a straight line, where an exponential average lags by (n − 1)/2 sessions.
   - OBV uses the financial volume, because that is what the bars carry.
3. **Figures:** built. Each horizon gives at most one figure, the most telling one that ends on one of its last two swing points.
   - **Order:** head and shoulders first, then flags, then triangles and rectangles, then double tops and bottoms.
   - **Equal prices:** prices closer than half an ATR count as equal.
   - **Broken:** the last close is beyond the confirming line. A close that went beyond the line and came back is a failed break, not a broken line.
   - **Triangles:** they need sides that have not met yet. Without that rule, a steep fall read as a triangle with a target near zero.
   - **Targets:** a target is the height of the figure moved from the line on the last session. The height is the opening swing for triangles and rectangles, and the pole for flags. A target that would fall to zero or below is left out.
4. **Screen:** built. One column: filters and the asset strip on top, then the asset with its sentence and decision, the chart, the horizons table, and the tabs Ideas, Options and Chart details.
   - **Chart:** daily, weekly and monthly candles; 60, 120 and 240 minutes are shown but disabled until intraday data exists. Periods 3M to 2Y, 1Y by default. The price pane is at least 480 px; each indicator pane adds 144 px.
   - **Levels:** with all horizons, the nearest support and resistance of each, merged within 1% (a merged level is drawn thicker); with one horizon, its zones within 20% of the price. At most six. Their names stand at the left and never overlap.
   - **Decision:** the API adds `against` to the decision, the horizons whose trend goes the other way, and the page says so in a sentence.
   - **Explanations:** each indicator has an "i" that says what it is, and a sentence that says what its value means for this asset. Each check of the regime is explained, and so is the result of all of them together.
   - **Languages:** English and Portuguese across the whole app. The language follows the browser until the user chooses one in the header; the choice is kept in local storage. Numbers, prices and dates follow the language, on the chart too.
   - Checked at 1440 by 900 and 390 wide, in light and dark, in both languages, with no horizontal overflow.
5. **Strategy builder:** built. The tab Build a strategy takes up to four legs, options of one expiry or the share, each bought or sold in a number of units.
   - `POST /api/v1/assets/{ticker}/strategies/evaluate` prices the legs at the last session and returns the money paid or received, the largest profit and loss, the break-evens, the Greeks of the whole position and the theoretical probability of a profit. It saves nothing. The page draws the payoff at expiry from the legs.
   - **Recording.** The design said no new endpoint, but a trade needs a suggestion, which holds the legs. So `POST /api/v1/assets/{ticker}/strategies` saves the strategy as an open suggestion with the structure `custom`, its legs per unit (the quantities divided by their greatest common divisor) and the number of units. It is then executed into the journal like any suggestion. The engine's suggestions stay once a day per structure; strategies built by hand are left out of them and of the histories. A user may save 50 a day per asset.
   - A suggestion may now have one leg and no largest loss, both only when built by hand.
   - Each idea now shows the money paid or received for a chosen number of units, the largest profit and loss in reais, its entry, target and stop, and its payoff graph with the target and the stop marked.

## Levels of the decision

Added on 2026-12-21. The page draws the zones of the horizons. The decision and the stops read the extremes of the last 20, 50, 100 and 200 sessions, which the API returns as `ranges`.

- **Sideways market:** an entry needs the price within one usual day's move (ATR) of the 20-session low or high, the 50-session one within one ATR of it, and the other edge at least twice the risk away. The risk is at least one ATR.
- **100 and 200 sessions** never block an entry. They tell for how long the level held (`held`). A history that is too short leaves them out.
- **Stops of ideas** go behind the 20-session level, between one and two ATR away.

The horizon zones were tried for the decision first. They lie so close to the price that 27 of the 30 most traded assets said enter, against 15 before.
