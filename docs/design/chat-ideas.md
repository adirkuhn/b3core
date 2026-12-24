# Ideas of the course chat

Built on 2026-12-24 from the strategies discussed in the course chat (the chat itself is not stored: no message, name
or number of it is in the repository). Every check runs at the end of the session, after the daily import.

## False breakout setup (I)

`chart.FalseBreakouts` looks for a session that broke the highest high or the lowest low of the 60 sessions before it
and closed back inside within 3 sessions. The level is the extreme of the false move; it confirms when a close passes
it the other way. A bearish false breakout (a false break up) calls for a leveraged fence, a bullish one for a sigo
(`triggerStructures`). It is stored with the other setups, so the Sinais page, the watchlist and the alerts show it.

## Structures (A to E)

All live in `domain/strategy/chat.go` and enter `regimeStructures` by regime and IV bracket.

| Structure | Legs | Kept when |
|---|---|---|
| `itm_gut` | Sell a call and a put in the money (a gut), buy a tail call | The credit beats the width of the gut by 25% |
| `covered_gut` | The gut plus a put at the call strike and a tail call | It still costs less than nothing |
| `leveraged_seagull` | Sell a put at delta 0.60, buy 10 call spreads near the money | No cost, or a credit |
| `locked_seagull` | The leveraged seagull with a put bought at the tail delta | No cost, or a credit |
| `tlad` | Sell 2 near calls and puts at one strike, buy 1 of each in the next expiry, wings or a tail call | A credit |
| `atlas` | `tlad` with wings at 4% | A credit |
| `strangle_long_put` | Buy 5 calls at delta 0.55 and 9 puts at the strike nearest the price, sell 5 tail calls | Limited loss |
| `box` | A bull call spread and a bear put spread on the same strikes | It lends at 1.02 times the Selic or more |
| `pmcc` / `pmcp` | Buy a deep option (delta 0.80) 80 to 130 sessions away, sell one at delta 0.30 in the month | Limited loss |

A box shows its annual rate (`plan.annual_rate`). Every idea shows a margin estimate (`plan.margin`): the worst
loss under a move of the price of `strategy.margin_shock` (15%) up or down. It is an estimate, not the margin of B3.

## Plan of a trade (H)

`PUT /api/v1/trades/{id}/plan` sets the stop and the target (loss and gain of the whole trade, in reais) and a price
of the share to manage it. The side of the point comes from the close when it was set (`plan_manage_from`). Credit
spreads and iron condors (`bull_put_spread`, `bear_call_spread`, `iron_condor`) are stopped, not managed: they need a
stop and take no point. An empty body removes the plan, where the structure allows it. Records
`journal.trade.planned`.

## The check of the journal (H, G, F)

The worker consumes `market.session.analysed` a second time (`journal_checker`). It finds the tenants with an open
trade through the security definer function `open_trade_tenants()`, which returns only ids, then checks each tenant
in its own transaction and records `journal.session.checked`. A user who turns off "Do Diário" (`journal` in the
alert rule) hears nothing of it.

| Kind | When | Told |
|---|---|---|
| `stop_reached` / `target_reached` | The result of the trade at the closes of the session reaches the stop or the target. Marks of an older session are not used. | Once after each change of the plan |
| `manage_point` | The low (point below) or the high (point above) reaches the point | Once after each change of the plan |
| `roll_due` (G) | A call sold in the money with 5 sessions or fewer to its expiry, a put with 12 or fewer | Once per leg |
| `mesh_step` (F) | For the open fences of a user on a share: a close that crosses 3% above the close on the day the last lot opened (another lot), or below the close of the first lot (close and turn to a rise) | On the crossing |

A roll buys back at the value in the money and sells the next series for at least that, plus a month (21 sessions) of
the Selic on the strike, plus `strategy.roll_extrinsic` (0.30). It rolls `strategy.roll_reduction` (10%) fewer
options. The step of a mesh is `strategy.mesh_step`.

Notifications of the journal carry `trade_id` and link to the trade in the journal. `notifications_once` includes
`trade_id` and `leg`, and the foreign key `(tenant_id, trade_id)` keeps them in the tenant of the trade.
