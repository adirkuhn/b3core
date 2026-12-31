# Ideas of swing trades

Status: built on 2026-12-31. The page Ideias has two tabs: Opções, as before,
and Swing trade, with trades of a few days in the share itself.

## The plan

`domain/swing` makes a plan from a setup of the last session. All plans follow
the same rules, so that what is shown is what was tested:

| Part | Rule |
|---|---|
| Setup | An entry of the decision (`trend`, `range_edge`, `reversal`), or a setup of the chart: Bollinger re-entry, early RSI breakout, RSI divergence, false breakout |
| Entry | A stop order one cent beyond the session, valid for 3 sessions |
| Stop | A quarter of a usual day (ATR) beyond the last swing known, at most 3 usual days from the entry |
| Target | The nearest level at least half a usual day ahead: a price where the share turned twice in 120 sessions, or the edge of 20, 50, 100 or 200 sessions. Without one, twice the risk |
| Refused | A target under 1.5 times the risk (`little_reward`), a stop too far (`far_stop`) |
| Time | 20 sessions after the entry |

## The odds

The job `swing_ideas` plays every plan of the last 500 sessions, each made with
only what was known that day, one at a time for each setup and side.

- A win is the target before the stop and in time. When a daily bar holds both,
  the stop counts. A gap through the stop is paid, and an entry at a gap is at the open.
- Costs are 0.1% of the entry. Brokerage, taxes and the rent of shares sold short are left out.
- Cases are joined over the liquid stocks (`signals.min_liquidity`) by setup, side and
  whether the target is nearer or farther than 2.25 risks. Those of the share
  weigh more the more there are: the others count as 20 cases.
- Fewer than 30 cases tell no rate ("Amostra pequena"), and are listed after the others.
- Plans with an average result of zero or less are left out (`losing`).

A test plays the plans on prices without memory: they must not gain. A gain there
would mean that the test reads the future.

### Limits

- The liquid stocks are those of today, so shares that fell out of the list are not counted.
- Prices are adjusted for splits, not for dividends: a large dividend can hit a stop.
- Many cases happen on the same days, so they are fewer independent ones than their number.
- The rate is the past, not a forecast.

## The list

`GET /api/v1/swing-ideas?direction=&setup=` (`listSwingIdeas`) returns:

- `watched`: every share of the watchlist, also without an idea, with the cause;
- `most_traded`: of the other `signals.top_shares` most traded stocks, those with an idea.

In each group the highest rate comes first. A share shows its surest idea. With
a filter, only shares with a matching idea are listed.

## Data, events, security

- `swing_readings` holds the last scan only, one row per share. It is market
  data, the same for every tenant, so it has no RLS. The ingest role replaces
  it, the application role reads it. An older session never replaces a later one.
- The watchlist is read in the tenant of the user, for that user.
- `chart.swing.scanned` is recorded once per scan, in the system tenant.
- The job runs an hour after the time of the daily prices. An admin can also run it
  for a session from the Admin Console.

## Not built

Prices of the session: an idea does not tell yet that its entry was reached,
or that the price ran away or hit the stop.
