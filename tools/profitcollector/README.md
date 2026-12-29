# Profit collector

Sends to b3core the quotes of the shares and options you follow, read from
your own Profit Pro through its RTD server, the same channel Excel uses.
b3core then prices the entries of your watchlist during the session at the
ask of the legs bought and the bid of the legs sold, and your prices to buy
and to sell, labelled "tempo real (Profit), HH:MM".

The quotes come under your licence of Profit, so only you read them. No route
of the market data API serves them, and no other user sees them.

## What it does and does not do

- It reads from b3core what to follow, every 10 minutes: the shares of your
  watchlist, the options in the legs of the ideas whose entry you follow and of
  your open trades and, unless you pass `--chain=false`, the ten strikes of each
  kind on each side of the spot of each share in its expiries of the next eight
  weeks. Shares, legs and monthly options, at most 1400, are followed all the
  time and sent every 5 minutes, what changed and the rest again so that b3core
  keeps them fresh.
- The weekly options take turns: 200 at a time are subscribed for 10 seconds,
  sent, and the next 200 follow. A round starts every `--weekly-every`, from
  `1m` to `15m`, 5 minutes by default, and b3core keeps each weekly fresh for
  the round and 5 minutes more. So Profit never follows more than 2000 tickers
  at once.
- Every 5 seconds it asks b3core which shares you have open in the page (at
  most three, the focus) and follows them and their chain up to eight weeks,
  within 20% of the spot, and sends them every 5 seconds. When you close the
  page they leave within 90 seconds. An older b3core without the focus is no
  reason to stop: it asks again every minute.
- When b3core is busy it waits as asked and longer after each failure, up to
  2 minutes, and sends the quotes again. When b3core refuses the key it stops.
- When Profit closes it tries again every minute.
- It never reads, asks for or sends your Profit or broker login, and it never
  reads the files of Profit: only the RTD interface Profit offers.
- The b3core key is kept in the Windows Credential Manager, never in a file or
  on the command line. It is of the realtime kind: it can read what to follow
  and send bars and quotes, nothing else. Revoke it in b3core at any time.
- It only talks to b3core over https.

## Build

On any computer with Go, from the repository:

```
make profitcollector
```

It writes `bin/profitcollector.exe`, a single file with nothing to install.

## Install

1. Copy `profitcollector.exe` to a folder of your own, such as
   `C:\b3core-profit`.
2. In b3core, open Conta → Chaves de API, create a key with the access
   "Só barras do MetaTrader 5 ou cotações do Profit" and copy it.
3. Save it in the Credential Manager:

   ```
   profitcollector.exe save-key
   ```

4. Open Profit, log in and leave it open. Check once by hand:

   ```
   profitcollector.exe run --url https://your-b3core-address --verbose
   ```

   Without `--verbose` it tells only when it connects, what it follows, the
   focus and the failures; with it, each push.

   It tells how many tickers it follows and how many quotes each push kept.
   Stop it with Ctrl+C.

## Run during the session

In Task Scheduler, create a task:

- Trigger: on weekdays at 09:50.
- Action: start `C:\b3core-profit\profitcollector.exe` with the arguments
  `run --url https://your-b3core-address`, starting in `C:\b3core-profit`.
- Settings: stop the task if it runs longer than 9 hours.
- Run only when the user is logged on, so that the task sees Profit and the
  Credential Manager of your Windows user.

## Fields of Profit

A topic is `<TICKER>_B_0` and a field: `DAT` and `HOR` (date and time of the
last trade, in the time of B3), `ULT` (last), `ABE`, `MAX`, `MIN` (open, high,
low), `FEC` (previous close), `OCP` and `OVD` (best bid and ask), `NEG`
(trades) and `VOL` (volume in reais). A zero price, an empty value or a dash
is sent as null.

## Tests

The tests need neither Windows nor Profit:

```
go test ./tools/profitcollector/
```
