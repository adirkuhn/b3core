# winbot

A trading bot for the mini index future of B3 (WIN), run on your own Windows
computer next to a logged-in MetaTrader 5. It reads the 60m, 30m, 15m, 5m, 1m,
30s and 5s charts, trades only when every technical sign agrees, asks an AI
model (Claude or Gemini) before each entry and sizes every trade by the money
it may lose. It starts in **simulation**: real market data, simulated fills.

**Trading futures can lose more than you expect. Run it in simulation for a
long time before you think about live mode, and never risk money you cannot
lose. Nothing here is investment advice.**

## How it decides

1. Every closed 1-minute bar (`signals.trigger_frame`) starts a check. Outside
   the hours, in a blackout, after a halt or in the cooldown after a trade, it
   stops there.
2. **Signs.** Each frame is read by its signs (`signals.frames`): trend (EMA 9
   and 21), momentum (RSI 14 and MACD), VWAP of the session, structure (swing
   highs and lows) and volume. One sign against, or a frame with too little
   history, and there is no trade. The AI is not asked.
   A move that has run is skipped before the AI is asked: a price more than
   `signals.max_vwap_atr` (1) ATRs of the 5-minute bars from the VWAP the
   way of the trade, or an RSI of the minute bars past `signals.rsi_limit`
   (70, or 30 for a short). With `signals.edge_atr` above 0, a buy must be
   that many ATRs of 5m under the top, and a sell over the bottom, of the last
   `signals.edge_bars` 5-minute bars, or of the session at 0. The `pullback` sign enters on the turn after the
   frame came back to its EMA 21, instead of on the run.
   The setups fire only on the bars of their event: `cross` (EMA 9 over
   or under the EMA 21 in the last 3 bars), `larry91` (setup 9.1: the EMA 9
   turned and the next bar broke the bar of the turn), `orb` (the close
   beyond the first 30 minutes of the session), `bollinger` (closed outside
   a band of 20 and 2, then a strong bar closed back inside), `donchian`
   (the close beyond the 20 bars before), `rsi2` (Connors: RSI 2 under 10
   over the EMA 50, or over 90 under it), `vwap_touch` (a touch of the VWAP
   in the last 3 bars and a bar turning away from it) and `rsi_break` (the
   RSI 14 broke the line of its last two falling highs, or rising lows,
   before the price broke the high, or low, of the stretch).
3. **Risk.** The stop is the ATR of the 5-minute bars times
   `atr_multiplier`, between the minimum and maximum points. The target is far
   enough that the net gain is `reward_risk` (3) times the net loss, costs
   included. Contracts are what the risk per trade pays for, capped by the
   most contracts and by what is left of the daily loss.
4. **Advisor.** The model gets the signs and recent bars of every frame and
   the plan, and answers a direction and a confidence. Only the same direction
   at `min_confidence` (80) or more lets the trade through. If the model fails,
   times out or answers in another shape, there is no trade. The model never
   sizes or places an order. After a refusal, the same side is not asked again
   for `advisor.cooldown_minutes` (5): the same picture gets the same answer,
   and each answer is a paid call.
5. **Order.** Market order, with the stop and target kept at their distances
   from the price filled. In live mode both are in MetaTrader 5, so they hold
   if the bot stops.

With `risk.partial_r` above 0, `risk.partial_contracts` (1) close when the
trade nets `partial_r` times its risk, and the stop of the rest moves to the
entry with its costs, so the rest ends at the target or at no loss. A trade
of too few contracts to keep one goes without it. In live mode the partial is
a market order the bot sends; if the bot stops before it, the first stop and
target still hold in MetaTrader 5.

`risk.daily_target`, above 0, stops the entries of a day once its closed
trades made that much.

The levels of the day are the high and low of the session before and of the
first candle of today (`signals.first_candle`, 5m by default, once it
closed). `level_break` points the way the last bar closed past a level, and
`level_reject` back from a level the last bar reached and closed away from:
it sells at a top and buys at a bottom. `risk.target_mode: level` aims at the
next level in the way of the trade and skips the trade when that level is
short of `reward_risk`; with no level in the way the target is by
`reward_risk`. `risk.stop_mode: first_candle` places the stop a tick behind
the first candle, under its low for a long, between the least and the most
stop.

`upbar` buys a bar with a higher high and a higher low than the bar before,
and sells a down bar, with a lower high and a lower low; `upbar_close` buys
a close over the close before and over its open, and sells the mirror.
`risk.stop_mode: bar` places the stop a tick behind the last bar of
`signals.stop_frame`, under its low for a long and over its high for a short.
`risk.target_mode: room` keeps the target by `reward_risk` and skips a trade
with a level of the day in its way short of the target: a resistance over a
buy, a support under a sell.

`signals.entry: break` waits, once the signs agree at the close of a trigger
bar, for the price to pass that bar, over its high for a buy and under its
low for a sell, for one more bar; it enters there or not at all. The default
`close` enters at the close.

`just` buys a bottom and sells a top, never the reverse: it buys when the last
bar broke the bottom of the `signals.just_bars` bars before it (12 by
default) with the price at least `signals.just_percent` (1 by default) under
the close of yesterday, as most breaks of a bottom are false; and sells the
break of a top that far over it. `signals.just_mode: confirm` waits for the
bar to close back over the bottom it broke, or under the top. Its long stop
and its partials are the risk settings: `min_stop_points`, `partial_points`,
`breakeven_r` and the like.

`level_bar` buys an up bar closed over a support it or the bar before
touched, coming from over it, whether the touch broke it or not; and sells a
down bar closed under a resistance touched from under. The supports and
resistances are the levels of the day: the high and low of yesterday and of
the first candle. `risk.stop_mode: prev_bar` places the stop behind the bar
before the last, the one before the up bar, and `risk.stop_offset_points`
that many points further. `risk.target_mode: ladder` aims one contract at
`reward_risk`, one at the next level past it and the rest at the level after
that (one stop further when a level is missing); at the first the stop of the
rest moves to the entry with its costs, and at the second to the first. It
takes no `partial_r`; `max_contracts: 3` gives a contract a target.

`velez` reads the SMA 20 and the SMA 200 of its frame. In a squeeze the two
are close and flat with the price near them, within `signals.velez_tight`
ATRs (1 by default), in one of the `signals.velez_bars` bars before the last
(6). Out of it, position 1, it buys a bar of power closed over both: an
elephant (a green at least 1.5 times the usual range, closed in its top
third), a bottoming tail (a lower wick twice the body), or a green closed
over the opens of the reds right before it; and sells the mirror under both.
In a hockey stick the SMA 20 is at least `signals.velez_wide` ATRs (3) from
the SMA 200 and the price 1.5 ATRs past the SMA 20; position 3 buys the
tail or the green that turns it after a fall, and sells the turn after a
rise. Between the two averages, the trap zone, it never trades.
`signals.velez_position` is 1, 3 or both (1 by default). Its frame needs 215
bars. On `2m`, the frame of the class, a recording without 2-minute bars
builds them from the session recorded before it, moved to the prices of the
contract of the day; a fetch records them.

`risk.max_bars`, above 0, closes a position at the market once it was held
that many bars of the trigger frame.

`risk.trail_bars`, above 0, moves the stop at each close of a bar of
`risk.trail_frame` (the stop frame when empty) behind the last that many
bars closed since the entry: `risk.trail_offset_points` (5 by default) under
their lowest low for a long, over their highest high for a short. It never
moves back.

`risk.pyramid_adds`, above 0, adds a contract each time the price goes
`risk.pyramid_step_r` (1 by default) times the risk in favour past the last
fill, at most that many times. The contracts added share the stop of the
position, and an add is not sent while all of them would lose at the stop
more than `risk.risk_per_trade` or the loss left of the day. A netting
account holds them in the same position.

`signals.orb_minutes`, above 0, is the range the sign `orb` breaks: the
high and low of those minutes from `signals.orb_start` (the open when empty),
as `orb_minutes=30 orb_start=10:00` for 10:00 to 10:30 (name the minutes
first in a try). `risk.stop_mode: range` places the stop a tick behind that
range. `risk.stop_mode: range_mid` places it a tick behind the middle of the
range, or of the first candle (`signals.first_candle`) without one.
`risk.regime_min_range_pct`, above 0, trades only on a day whose last
`risk.regime_days` sessions (10 by default) moved on average at least that
percent of their close, high to low, from the hourly bars: the bot stays out
of a calm market, and out when it knows fewer sessions.
`risk.target_mode: none` places no target, so the trade exits
at its stop, as it moves, or at the end of the session.

`risk.target_points` and `risk.partial_points`, above 0, place the target
and the partial at those points from the entry, as the order strategies of
a chart platform do in ticks (a tick of the mini index is 5 points):
`min_stop_points=80 max_stop_points=80 max_contracts=2 target_points=200
partial_points=50 partial_contracts=1` is 2 contracts, a loss of 16 ticks,
one out at 10 ticks and the other at 40 with the stop at breakeven.
`signals.side` trades both ways, or only long or short.

With `risk.breakeven_r` above 0, the stop moves to the entry with its costs
once the trade went that many stops in favour; with `risk.trail_r` above 0,
it follows the best price one stop behind from that many stops. In live mode
the bot moves the stop in MetaTrader 5.

During the trade: when the loss of the day, closed and open, reaches
`max_daily_loss`, the position is closed and the day halts. Positions are
closed `flatten_before_close_minutes` before the close. A restart sums the
trades of the day again, so it does not reset the daily loss.

## Install

1. Install Python 3.11+ for Windows. In the folder of the bot, such as
   `C:\b3core-profit`, give it the MetaTrader 5 package:

   ```
   py -m venv .venv
   .venv\Scripts\pip install MetaTrader5
   ```

2. Build on any computer with Go: `make winbot`, and copy `bin/winbot.exe` and
   the `bridge` folder there.
3. Open MetaTrader 5, log in and add the current WIN contract to Market
   Watch.
4. Run `winbot`. Everything is set inside the app; there is no file to edit.
   The first start opens the **Settings** tab with cautious defaults in
   simulation. There:
   - type the API key of Claude or Gemini: it is hidden and kept in the
     Windows Credential Manager;
   - check the risk, the session, the signs of every frame and the advisor;
   - if MetaTrader 5 is not found by itself, give the path of its
     `terminal64.exe`.

   Press `s` to start. When the bot cannot start, such as with no key or
   MetaTrader 5 closed, the app stays open on Settings and tells why; fix it
   and press `s` again. After a change, `s` restarts the bot with it (when
   flat).

The default Claude model is `claude-opus-5-6`, which needs 30-day data
retention on your Anthropic account; set the model to another, such as
`claude-opus-5-5`, if your account has zero retention. For Gemini, name the
model, such as `gemini-2.5-pro`. Every check that reaches the advisor is a
paid API call.

`symbol: auto` picks the contract of the next even month, rolled `roll_days`
before expiry; set it by hand when a holiday moves an expiry.

## The screen

- **1 Trading**: price, position with stop, target and open result, the daily
  loss used, the signs of every frame and the latest decisions with the answer
  of the advisor.
- **2 Stats**: today and all trades of the mode: win and loss rate, net, gross
  profit and loss, average win and loss, payoff, profit factor, best, worst,
  max drawdown, and the trades of the day.
- **2 Stats** also shows what works, over every trade of the mode: the
  results by exit, hour, side and AI confidence; how far the losers went in
  favour before the stop (and how many were 1R up), and how far the winners
  went against. `e` exports every trade to `data\export\trades-<mode>-<time>.csv`
  for a spreadsheet: one row a trade, with the entry, stop, target, exit, net,
  R, the excursions, the advice and its reasons, the decision to enter and one
  column for every sign read at the entry.
- **3 Settings**: every setting, by section, and the API
  keys. Enter edits a value or moves to the next choice. Each frame is a row
  of boxes: `[on]` or `[off]`, then trend, momentum, vwap, structure and
  volume; ←→ move between them and space or enter marks one. A frame turned
  on again takes back the signs it had, and the last sign of a frame on
  cannot be taken off: turn the frame off instead. Risk settings apply
  at once when flat and are locked while a position is open; the rest on the
  next start.
- `s` start or restart, `k` kill switch (closes the position and halts the
  day), `f` close the position, `r` resume after a kill switch (a daily loss
  halt stays), `q` quit. Every action asks for `y`.

Logs go to `data/winbot.log`, decisions to `data/decisions-<mode>-<day>.jsonl`
and trades to `data/trades-<mode>.jsonl`. Simulation and live keep apart.

## Replay

Each run records its bars and ticks in `data/recordings/<day>`. Trade a day
again with the same engine and simulated fills:

```
winbot replay -day 2026-12-29
```

With the advisor provider set to `none` in Settings, the replay trades on the signs alone, at no API
cost. Live mode always needs an advisor.

## Backtest

Record the past sessions from MetaTrader 5, with the terminal open and
logged in, then replay them all:

```
winbot fetch -weeks 8
winbot backtest -from 2026-11-04 -to 2026-12-29 -try "reward_risk=2" -try "trigger_frame=5m stop_frame=5m"
```

The fetch reads the trades of each day the terminal still has, and builds
four ticks a minute from the minute bars of older days, marked `synthetic`:
their results are an estimate, and their 5 and 30 second bars are not real.
Days already recorded stay. `-weeks` goes up to 105, two years, as far as
the terminal still has the contracts. The backtest never asks the advisor: it measures
the signs and the risk. Each `-try` changes settings by their names in
winbot.yaml (`reward_risk`, `atr_multiplier`, `min_stop_points`,
`max_stop_points`, `max_contracts`, `partial_r`, `partial_contracts`, `max_bars`,
`risk_per_trade`, `max_daily_loss`, `daily_target`, `max_trades`, `max_consecutive_losses`,
`target_mode`, `stop_mode`, `first_candle`,
`breakeven_r`, `trail_r`, `target_points`, `partial_points`, `side`,
`edge_atr`, `edge_bars`, `entry`, `just_percent`, `just_bars`, `just_mode`,
`velez_position`, `velez_tight`, `velez_wide`, `velez_bars`, `stop_offset_points`,
`trail_bars`, `trail_frame`, `trail_offset_points`, `orb_minutes`, `orb_start`, `regime_days`, `regime_min_range_pct`,
`max_vwap_atr`, `rsi_limit`, `trigger_frame`, `stop_frame`,
`cooldown_minutes`, `no_entry_first_minutes`, `no_entry_last_minutes`,
`blackouts=11:00-12:00+15:00-16:00` or `blackouts=none`, and
`frames.1m=trend+pullback` or `frames.30s=off`), and
gets a row of trades, win rate, net, profit factor, drawdown and days up. The
current settings are split by hour, side and exit, with why they did not
enter.

## Strategies

Keep the strategies you test in winbot.yaml, each a name and its changes to
the settings, written as a `-try`:

```yaml
strategy: hours-1.5r
strategies:
    hours-1.5r: no_entry_first_minutes=60 blackouts=11:00-12:00 reward_risk=1,5
    5m-only: frames.1m=off stop_frame=5m
```

`strategy` names the one that runs, or `none` for the settings as they are;
choose it in Settings. The changes apply over the settings at each start and
replay, and the file keeps the settings themselves. `winbot backtest
-strategies` adds a row for each strategy saved, and `-try strategy=5m-only`
tries one.

`-try "book=orb+trend book_daily_loss=1200"` trades saved strategies together,
a slot each with its own settings and limits, under one loss of the day: once
the trades of the day closed so far lost it, no slot opens another, and a
trade risking more than the day has left is skipped. A trade open then runs to
its own exit. `book_max_contracts=4` holds at most that many contracts open
across the slots: a trade that would hold more is skipped, and an add that
would is not sent, nor the later adds of that trade. The column `contracts`
is the mean of the most contracts a trade held, the adds counted. The book is a backtest only for now: the bot trades one
strategy, since a netting account holds one position of the symbol.

## Live mode

Choose `live` as the mode in Settings and press `s`. The app shows your limits
and you type `LIVE`. The bridge only accepts orders when
started that way; in simulation it refuses every order. Algo Trading must be
on in MetaTrader 5. Try a demo account first.

## What it does not do

- It never reads, asks for or sends your broker login.
- It opens no network port: the bridge speaks with the bot on its standard
  input and output.
- It only sends market data to the AI provider, never your account or keys.
