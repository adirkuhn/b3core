# MetaTrader 5 collector

Sends the 5-minute bars of the shares in your watchlist from your own
MetaTrader 5 to b3core. b3core then tells your buy and sell prices during the
session, labelled "tempo real (MT5), HH:MM", and shows the last bar on the
watchlist and on the page of the share.

The bars come from your broker, under its licence, so only you read them. No
route of the market data API serves them.

## What it does and does not do

- Every run reads the shares of your watchlist, reads their 5-minute bars from
  the terminal that is open on this computer and sends them in one push.
- It uses the account the terminal is already logged in to. It never reads,
  asks for or sends your broker login or password.
- The b3core key is kept in the Windows Credential Manager, never in a file or
  on the command line.
- The key is of the "MetaTrader 5 bars only" kind: it can read the shares to
  send and send bars, nothing else. Revoke it in b3core at any time.
- It only talks to b3core over https.

Options are not sent: brokers such as BTG only publish the cash market in
MetaTrader 5. The entries of option structures are priced from the delayed
quotes of B3, labelled "B3, 15 min de atraso".

## Install

1. Install Python 3.11 or later for Windows, from python.org.
2. In a folder of your own, such as `C:\b3core-mt5`, copy `collector.py` and
   `requirements.txt`, then run:

   ```
   py -m venv .venv
   .venv\Scripts\pip install -r requirements.txt
   ```

3. In b3core, open Conta → Chaves de API, create a key with the access
   "Só barras do MetaTrader 5" and copy it.
4. Save it in the Credential Manager:

   ```
   .venv\Scripts\python collector.py save-key
   ```

5. Open MetaTrader 5, log in and leave it open. Check once by hand:

   ```
   .venv\Scripts\python collector.py run --url https://your-b3core-address
   ```

   It prints how many bars were stored.

## Run every 5 minutes

In Task Scheduler, create a task:

- Trigger: daily, repeat every 5 minutes for 1 day, from 09:55 to 18:30 on
  weekdays.
- Action: start `C:\b3core-mt5\.venv\Scripts\pythonw.exe` with the arguments
  `collector.py run --url https://your-b3core-address`, starting in
  `C:\b3core-mt5`.
- Run only when the user is logged on, so that the task sees the terminal and
  the Credential Manager of your Windows user.

b3core accepts one push a minute per key, at most 500 bars, each at most two
days old. A bar sent again replaces the earlier one, so the bar that is still
forming is corrected on the next run.

## Time zone

MetaTrader 5 tells the time of the broker server. Brokers of B3 run on the
time of Brasília, so the collector takes 180 minutes from UTC by default. If
your broker runs on another time, pass `--server-offset` with its difference to
UTC in minutes, such as `--server-offset 0`.

## Tests

The tests need neither Windows nor a terminal:

```
python3 -I -m unittest discover -s tools/mt5collector -t tools/mt5collector
```
