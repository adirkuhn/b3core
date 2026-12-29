# winbot: trading bot for the mini index future

A program of its own in `tools/winbot`, run on the trader's Windows computer
next to MetaTrader 5. It does not talk to the b3core server: it trades with no
dependency on it. The user approved the plan on 2026-12-29.

## Layers

The same rule as the server, checked by `internal/archtest`: the bot's
`domain` imports nothing of its `application` or `infrastructure`, its
`application` nothing of its `infrastructure`, and the bot and the server
never import each other.

- `domain/market`: ticks, bars of 5s to 60m, aggregation, series.
- `domain/contract`: WIN symbol of the day and its roll.
- `domain/indicator`: EMA, RSI, MACD, ATR, VWAP, swings.
- `domain/signal`: the signs of each frame and the rule that all agree.
- `domain/risk`: money in centavos, sizing by risk, 1 to 3 with costs, the
  daily loss.
- `domain/session`: hours, blackouts, holidays, flatten time, on the clock of
  Brasília.
- `domain/advice`: the advisor's answer and when it backs a trade.
- `domain/trade`: positions, simulated exits, closed trades, stats.
- `application`: ports (Feed, Clock, Broker, Advisor, Journal) and the engine.
- `infrastructure`: MT5 bridge client, feed and live broker; simulated broker;
  Claude (Anthropic Go SDK, structured output, server-side fallbacks) and
  Gemini (REST) advisors; JSON lines journal; recording and replay; settings
  file; Windows Credential Manager; the Bubble Tea screen.

## Settled

- Settings are one local file, `winbot.yaml`, edited by hand or on the screen.
  API keys live only in the Windows Credential Manager.
- Simulation is the default; live needs `mode: live`, an advisor, Algo
  Trading on and typing `LIVE` at the start.
- The risk gate has the last word. The AI can stop a trade, never open, size
  or move one. Its answer is parsed strictly and stripped of control
  characters before it reaches the journal or the screen.
- MT5 has no 30s or 5s bars: they are built from ticks, with a backlog of 30
  minutes read at the start.
- B3 runs on exchange execution: the stop and target are placed on the
  position after the fill, at their distance from the price filled. If they
  cannot be placed, the bridge closes the position.

## Not built

- The push of the journal to b3core for a page of the site. The bot works
  without it; it needs an OpenAPI contract, events and RLS in the server.
- A holiday calendar: holidays are listed in the settings.
