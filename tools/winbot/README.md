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
3. **Risk.** The stop is the ATR of the 5-minute bars times
   `atr_multiplier`, between the minimum and maximum points. The target is far
   enough that the net gain is `reward_risk` (3) times the net loss, costs
   included. Contracts are what the risk per trade pays for, capped by the
   most contracts and by what is left of the daily loss.
4. **Advisor.** The model gets the signs and recent bars of every frame and
   the plan, and answers a direction and a confidence. Only the same direction
   at `min_confidence` (80) or more lets the trade through. If the model fails,
   times out or answers in another shape, there is no trade. The model never
   sizes or places an order.
5. **Order.** Market order, with the stop and target kept at their distances
   from the price filled. In live mode both are in MetaTrader 5, so they hold
   if the bot stops.

During the trade: when the loss of the day, closed and open, reaches
`max_daily_loss`, the position is closed and the day halts. Positions are
closed `flatten_before_close_minutes` before the close. A restart sums the
trades of the day again, so it does not reset the daily loss.

## Install

1. Install Python 3.11+ for Windows and, in this folder:

   ```
   py -m venv .venv
   .venv\Scripts\pip install MetaTrader5
   ```

   Set `mt5.python` to `.venv\Scripts\python.exe`.
2. Build on any computer with Go: `make winbot`, and copy `bin/winbot.exe` and
   the `bridge` folder here.
3. `winbot init` writes `winbot.yaml` with cautious defaults. Review it.
4. Save the key of the advisor in the Windows Credential Manager (it is never
   in a file or on the command line):

   ```
   winbot save-key claude     # an Anthropic API key, sk-ant-...
   winbot save-key gemini     # and set advisor.model, such as gemini-2.5-pro
   ```

   The default Claude model is `claude-opus-5-6`, which needs 30-day data
   retention on your Anthropic account; set `advisor.model` to another, such
   as `claude-opus-5-5`, if your account has zero retention. Every check that
   reaches the advisor is a paid API call.
5. Open MetaTrader 5, log in and add the current WIN contract to Market
   Watch. `symbol: auto` picks it (the contract of the next even month, rolled
   `roll_days` before expiry); set it by hand when a holiday moves an expiry.
6. Run `winbot`.

## The screen

- **1 Trading**: price, position with stop, target and open result, the daily
  loss used, the signs of every frame and the latest decisions with the answer
  of the advisor.
- **2 Stats**: today and all trades of the mode: win and loss rate, net, gross
  profit and loss, average win and loss, payoff, profit factor, best, worst,
  max drawdown, and the trades of the day.
- **3 Settings**: edit `winbot.yaml`. Risk settings apply at once when flat
  and are locked while a position is open; the rest on the next start.
- `k` kill switch (closes the position and halts the day), `f` close the
  position, `r` resume after a kill switch (a daily loss halt stays), `q`
  quit. Every action asks for `y`.

Logs go to `data/winbot.log`, decisions to `data/decisions-<mode>-<day>.jsonl`
and trades to `data/trades-<mode>.jsonl`. Simulation and live keep apart.

## Replay

Each run records its bars and ticks in `data/recordings/<day>`. Trade a day
again with the same engine and simulated fills:

```
winbot replay -day 2026-12-29
```

With `advisor.provider: none` the replay trades on the signs alone, at no API
cost. Live mode always needs an advisor.

## Live mode

Set `mode: live`. At the start the bot shows the account kind (demo or real)
and your limits, and you type `LIVE`. The bridge only accepts orders when
started that way; in simulation it refuses every order. Algo Trading must be
on in MetaTrader 5. Try a demo account first.

## What it does not do

- It never reads, asks for or sends your broker login.
- It opens no network port: the bridge speaks with the bot on its standard
  input and output.
- It only sends market data to the AI provider, never your account or keys.
