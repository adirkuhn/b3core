# Signals and alerts

The engine already finds the early RSI breakout (`rsi_early_breakout`) of one
asset when its page is opened. This design looks for it in every liquid share
after each session, lists what it finds, and tells the users who asked.

## The scan

- The job `signals` runs half an hour after the daily prices, like the
  scenarios. It reads the last 300 sessions of every share whose average
  traded value over `screener.liquidity_sessions` is at least
  `signals.min_liquidity` (default R$ 2,500,000), on prices adjusted for splits.
- It keeps the early breakouts whose session is among the last
  `setupConfirmBars` (10) sessions, because only those can still be confirmed.
  Each one is a row of `chart_signals`, keyed by ticker, setup, direction and
  date. The row keeps the level, the status, the session that confirmed it and
  the line of the RSI that was broken.
- The table holds market data, the same for every tenant, so it has no RLS.
  The ingest role writes it and the application role reads it.
- A breakout found for the scanned session records `chart.signal.detected`.
  A pending one whose price closed beyond its level in the scanned session
  records `chart.signal.confirmed`. Rows found for older sessions, as on the
  first run, record nothing, so nobody is told about old news.

## The page

`GET /api/v1/signals` lists the signals of the last ten sessions, newest
first, with the name, close and traded value of the share and the distance
from the close to the level. Filters: direction, status and setup.

## Alerts

Each user has one rule, in `alert_rules`:

- the directions to hear about (bullish, bearish or both);
- the tickers, or none for every share that is scanned;
- whether to hear about the confirmation as well;
- whether to send it to Telegram too.

`GET`, `PUT` and `DELETE /api/v1/alerts/rules` read, replace and remove it.

### Telling the users

A consumer of `chart.signal.detected` and one of `chart.signal.confirmed`, in
the worker, turn a signal into notifications:

1. The function `alert_tenants` (security definer) returns the tenants that
   have a rule matching the signal. It returns ids and nothing else.
2. For each of them, in a transaction of that tenant, the rules are read
   again under RLS, a row of `notifications` is added for each user that
   matches, and `alert.notification.created` is recorded for each new row
   that should go to Telegram. A notification is unique per user, signal and
   kind, so a redelivered event adds nothing.

`GET /api/v1/notifications` lists the latest notifications of the user with
the number unread. `POST /api/v1/notifications/read` marks them read.

### Telegram

- A platform admin sets `telegram.bot_token` (secret) and
  `telegram.bot_username` in the Admin Console.
- `POST /api/v1/notifications/telegram/link` returns a link
  `https://t.me/<bot>?start=<code>`. The code is random, valid for
  15 minutes and for one use; a new code replaces the earlier ones of the user. Only its SHA-256 is stored.
- The worker reads the updates of the bot by long polling, so no public
  endpoint is needed. `/start <code>` links the chat to the user that asked
  for the code. The function `telegram_code_owner` (security definer) finds
  that user from the hash. `/stop`, or `DELETE /api/v1/notifications/telegram`,
  ends the link.
- A consumer of `alert.notification.created` sends the message. The bot talks
  only to `api.telegram.org`. A missing token skips the message.

## Events

| Type | Tenant | Payload |
|---|---|---|
| `chart.signal.detected` | system | ticker, setup, direction, date, level |
| `chart.signal.confirmed` | system | ticker, setup, direction, date, level, confirmed on |
| `alert.notification.created` | user's | notification |
| `alert.telegram.linked` | user's | user |
| `alert.telegram.unlinked` | user's | user |

## Security

- `alert_rules`, `notifications`, `telegram_links` and `telegram_codes` are
  tenant tables with forced RLS and an isolation test.
- The two security definer functions return only what the next step needs
  and take bound arguments.
- The worker gets `MASTER_KEY` to read the bot token.
- Messages carry no personal data: ticker, setup, level and a link.

## Limits

The scan uses closes, so a signal is known after the evening import. Alerts
while the session is open, from delayed quotes and five-minute candles, can
follow later.
