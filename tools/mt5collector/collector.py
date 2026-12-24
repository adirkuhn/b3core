"""Send the 5-minute bars of a MetaTrader 5 to b3core.

Runs on Windows next to a logged-in MetaTrader 5 terminal. Each run reads the
shares of the watchlist from b3core, reads their 5-minute bars from the
terminal and sends them. Task Scheduler runs it every 5 minutes.

The API key is kept in the Windows Credential Manager, never in a file or an
argument. The broker login stays in the terminal: this program never reads,
asks for or sends it.
"""

from __future__ import annotations

import argparse
import json
import sys
import time
import urllib.error
import urllib.parse
import urllib.request
from dataclasses import dataclass

SERVICE = "b3core-mt5"
KEY_NAME = "api-key"
INTERVAL = 300
WINDOW = 48 * 3600
MAX_BARS = 500
MAX_PER_SHARE = 120
# Brokers of B3 run their MetaTrader 5 servers on the time of Brasília.
DEFAULT_SERVER_OFFSET_MINUTES = -180
TIMEOUT = 20


@dataclass(frozen=True)
class Bar:
    ticker: str
    at: int  # seconds since the epoch, UTC
    open: float
    high: float
    low: float
    close: float
    volume: int

    def valid(self, now: float) -> bool:
        prices = (self.open, self.high, self.low, self.close)
        return (
            self.at % INTERVAL == 0
            and now - WINDOW <= self.at <= now
            and all(0 < p <= 1_000_000 for p in prices)
            and self.volume >= 0
            and self.low <= min(self.open, self.close)
            and self.high >= max(self.open, self.close)
        )

    def payload(self) -> dict:
        return {
            "ticker": self.ticker,
            "at": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime(self.at)),
            "open": self.open,
            "high": self.high,
            "low": self.low,
            "close": self.close,
            "volume": self.volume,
        }


def bars_of(ticker: str, rates, offset_minutes: int, now: float) -> list[Bar]:
    """Turns the rates of MetaTrader 5, on the time of its server, into bars in UTC.

    Bars that b3core would refuse are left out, so that one of them does not
    lose the whole push.
    """
    out = []
    for r in rates:
        volume = int(r["real_volume"]) or int(r["tick_volume"])
        bar = Bar(
            ticker=ticker,
            at=int(r["time"]) - offset_minutes * 60,
            open=float(r["open"]),
            high=float(r["high"]),
            low=float(r["low"]),
            close=float(r["close"]),
            volume=volume,
        )
        if bar.valid(now):
            out.append(bar)
    return out


def per_share(tickers: list[str]) -> int:
    """How many bars of each share fit in one push."""
    if not tickers:
        return 0
    return max(1, min(MAX_PER_SHARE, MAX_BARS // len(tickers)))


class Client:
    """Talks to b3core with a key of the realtime kind."""

    def __init__(self, base_url: str, key: str, opener=urllib.request.urlopen):
        self.base = check_url(base_url)
        self.key = key
        self.open = opener

    def _request(self, method: str, path: str, body: dict | None = None) -> dict:
        data = None if body is None else json.dumps(body).encode()
        request = urllib.request.Request(self.base + path, data=data, method=method)
        request.add_header("Authorization", "Bearer " + self.key)
        request.add_header("Accept", "application/json")
        if data is not None:
            request.add_header("Content-Type", "application/json")
        try:
            with self.open(request, timeout=TIMEOUT) as response:
                return json.loads(response.read() or b"{}")
        except urllib.error.HTTPError as error:
            # The problem names a code; the key is never part of the message.
            code = ""
            try:
                code = json.loads(error.read()).get("code", "")
            except (ValueError, AttributeError):
                pass
            raise CollectorError(f"{method} {path}: HTTP {error.code} {code}".strip()) from None
        except urllib.error.URLError as error:
            raise CollectorError(f"{method} {path}: {error.reason}") from None

    def tickers(self) -> list[str]:
        return list(self._request("GET", "/api/v1/realtime/tickers").get("tickers", []))

    def push(self, bars: list[Bar]) -> dict:
        return self._request("POST", "/api/v1/realtime/bars", {"bars": [b.payload() for b in bars]})


class CollectorError(Exception):
    pass


def check_url(url: str) -> str:
    """Only https, or http to this computer for a test, so the key never travels in clear."""
    parts = urllib.parse.urlsplit(url)
    local = parts.hostname in ("localhost", "127.0.0.1", "::1")
    if parts.scheme != "https" and not (parts.scheme == "http" and local):
        raise CollectorError("the address of b3core must use https")
    if parts.username or parts.password or parts.query or parts.fragment or not parts.hostname:
        raise CollectorError("the address of b3core must be like https://b3core.example.com")
    return f"{parts.scheme}://{parts.netloc}{parts.path.rstrip('/')}"


def collect(client: Client, terminal, offset_minutes: int, now: float) -> dict:
    """One run: the shares to send, their bars, one push."""
    tickers = client.tickers()
    count = per_share(tickers)
    bars: list[Bar] = []
    for ticker in tickers:
        rates = terminal.rates(ticker, count)
        bars.extend(bars_of(ticker, rates, offset_minutes, now))
    if not bars:
        return {"stored": 0, "ignored": 0, "notifications": 0}
    return client.push(bars[:MAX_BARS])


class Terminal:
    """The MetaTrader 5 terminal that is open and logged in on this computer."""

    def __init__(self, path: str | None = None):
        import MetaTrader5 as mt5  # Windows only

        self.mt5 = mt5
        # Without a login, initialize attaches to the account the terminal already uses.
        ok = mt5.initialize(path) if path else mt5.initialize()
        if not ok:
            raise CollectorError(f"MetaTrader 5 did not start: {mt5.last_error()}")

    def rates(self, ticker: str, count: int):
        mt5 = self.mt5
        if not mt5.symbol_select(ticker, True):
            return []
        rates = mt5.copy_rates_from_pos(ticker, mt5.TIMEFRAME_M5, 0, count)
        return [] if rates is None else rates

    def close(self) -> None:
        self.mt5.shutdown()


def stored_key() -> str:
    import keyring  # Windows Credential Manager

    key = keyring.get_password(SERVICE, KEY_NAME)
    if not key:
        raise CollectorError("no key: run collector.py save-key first")
    return key


def save_key() -> None:
    import getpass

    import keyring

    key = getpass.getpass("Key of the MetaTrader 5 kind from b3core (it is not shown): ").strip()
    if not key.startswith("b3k_"):
        raise CollectorError("a key of b3core starts with b3k_")
    keyring.set_password(SERVICE, KEY_NAME, key)
    print("Saved in the Windows Credential Manager.")


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    sub = parser.add_subparsers(dest="command", required=True)
    sub.add_parser("save-key", help="keep the key in the Windows Credential Manager")
    run = sub.add_parser("run", help="send the bars once")
    run.add_argument("--url", required=True, help="address of b3core, such as https://b3core.example.com")
    run.add_argument("--terminal", help="path of terminal64.exe, when more than one is installed")
    run.add_argument(
        "--server-offset",
        type=int,
        default=DEFAULT_SERVER_OFFSET_MINUTES,
        help="minutes between the time of the broker server and UTC (-180 for Brasília)",
    )
    args = parser.parse_args(argv)
    try:
        if args.command == "save-key":
            save_key()
            return 0
        client = Client(args.url, stored_key())
        terminal = Terminal(args.terminal)
        try:
            result = collect(client, terminal, args.server_offset, time.time())
        finally:
            terminal.close()
        print(f"stored {result['stored']}, ignored {result['ignored']}, notifications {result['notifications']}")
        return 0
    except CollectorError as error:
        print(f"error: {error}", file=sys.stderr)
        return 1


if __name__ == "__main__":
    sys.exit(main())
