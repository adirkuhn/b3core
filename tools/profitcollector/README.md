# Profit collector

Sends to b3core the quotes of the shares and options you follow, read from
your own Profit Pro through its RTD server, the same channel Excel uses.
b3core then prices the entries of your watchlist during the session at the
ask of the legs bought and the bid of the legs sold, and your prices to buy
and to sell, labelled "tempo real (Profit), HH:MM".

The quotes come under your licence of Profit, so only you read them. No route
of the market data API serves them, and no other user sees them.

## What it does and does not do

- It reads from b3core what to follow: the shares of your watchlist, the
  options in the legs of the ideas whose entry you follow and of your open
  trades and, unless you pass `--chain=false`, the ten strikes of each kind on
  each side of the spot of each share in its next two monthly expiries. At most
  1000 tickers. It reads the list again every 10 minutes.
- It subscribes them in the RTD server of the Profit open on this computer and,
  every 15 seconds, sends what changed. Every ticker is sent again at least
  every 5 minutes, so b3core, which prices only quotes of the last 15 minutes,
  keeps them.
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
