"""Bridge between the winbot and a MetaTrader 5 terminal.

The bot starts this program and speaks JSON lines with it on stdin and
stdout: no network port is opened. Each request is {"id", "op", ...} and each
answer {"id", "ok", "result"} or {"id", "ok": false, "error"}.

Orders are refused unless the program was started with --live, so that a
simulation can never send one. The broker login stays in the terminal: this
program never reads, asks for or sends it.

Times are those of the MetaTrader 5 server, in milliseconds or seconds since
the epoch as the terminal gives them; the bot turns them into UTC.
"""

from __future__ import annotations

import argparse
import json
import sys
from datetime import datetime, timezone
from typing import Any, Callable

MAGIC = 260_1229  # marks the orders of the bot
FRAMES = {"1m": "TIMEFRAME_M1", "2m": "TIMEFRAME_M2", "5m": "TIMEFRAME_M5", "15m": "TIMEFRAME_M15", "30m": "TIMEFRAME_M30", "60m": "TIMEFRAME_H1"}
MAX_BARS = 2000
MAX_TICKS = 50_000
MAX_VOLUME = 100
MAX_TICK_RANGE_MS = 3600 * 1000  # a read of past trades covers an hour at most
MAX_RANGE_TRADES = 150_000  # an answer stays under the 16 MB a line the bot reads


class BridgeError(Exception):
    pass


class Bridge:
    def __init__(self, mt5: Any, live: bool):
        self.mt5 = mt5
        self.live = live

    def handle(self, req: dict) -> Any:
        op = req.get("op")
        handler: Callable[[dict], Any] | None = {
            "hello": self.hello,
            "bars": self.bars,
            "ticks": self.ticks,
            "rates_range": self.rates_range,
            "ticks_range": self.ticks_range,
            "positions": self.positions,
            "position": self.position,
            "open": self.open,
            "close": self.close,
            "reduce": self.reduce,
            "add": self.add,
            "move_stop": self.move_stop,
        }.get(op)
        if handler is None:
            raise BridgeError(f"unknown op {op!r}")
        return handler(req)

    def _symbol(self, req: dict) -> str:
        symbol = req.get("symbol")
        if not isinstance(symbol, str) or not symbol.isalnum() or len(symbol) > 16:
            raise BridgeError("bad symbol")
        if not self.mt5.symbol_select(symbol, True):
            raise BridgeError(f"symbol {symbol} not in the terminal")
        return symbol

    def hello(self, _req: dict) -> dict:
        info = self.mt5.account_info()
        term = self.mt5.terminal_info()
        if info is None or term is None:
            raise BridgeError("the terminal is not logged in")
        modes = {0: "demo", 1: "contest", 2: "real"}
        return {
            "account_mode": modes.get(int(info.trade_mode), "unknown"),
            "trade_allowed": bool(term.trade_allowed) and bool(info.trade_allowed),
            "live": self.live,
        }

    def bars(self, req: dict) -> list:
        symbol = self._symbol(req)
        frame = FRAMES.get(req.get("frame"))
        if frame is None:
            raise BridgeError("bad frame")
        count = min(max(int(req.get("count", 0)), 1), MAX_BARS)
        # Position 1 leaves out the bar being built.
        rates = self.mt5.copy_rates_from_pos(symbol, getattr(self.mt5, frame), 1, count)
        if rates is None:
            raise BridgeError(f"no bars: {self.mt5.last_error()}")
        out = []
        for r in rates:
            volume = int(r["real_volume"]) or int(r["tick_volume"])
            out.append({"t": int(r["time"]), "o": float(r["open"]), "h": float(r["high"]), "l": float(r["low"]), "c": float(r["close"]), "v": volume})
        return out

    def ticks(self, req: dict) -> list:
        symbol = self._symbol(req)
        since_ms = int(req.get("since_ms", 0))
        ticks = self.mt5.copy_ticks_from(symbol, since_ms / 1000, MAX_TICKS, self.mt5.COPY_TICKS_ALL)
        if ticks is None:
            raise BridgeError(f"no ticks: {self.mt5.last_error()}")
        out = []
        for t in ticks:
            if int(t["time_msc"]) < since_ms:
                continue
            out.append({"ms": int(t["time_msc"]), "last": float(t["last"]), "bid": float(t["bid"]), "ask": float(t["ask"]), "v": int(t["volume"])})
        return out

    @staticmethod
    def _at(seconds: float) -> datetime:
        # The terminal takes the times of its server as if they were UTC.
        return datetime.fromtimestamp(seconds, tz=timezone.utc)

    def rates_range(self, req: dict) -> list:
        symbol = self._symbol(req)
        frame = FRAMES.get(req.get("frame"))
        if frame is None:
            raise BridgeError("bad frame")
        start, end = int(req.get("from_s", 0)), int(req.get("to_s", 0))
        if start <= 0 or end <= start:
            raise BridgeError("bad range")
        rates = self.mt5.copy_rates_range(symbol, getattr(self.mt5, frame), self._at(start), self._at(end))
        if rates is None:
            raise BridgeError(f"no bars: {self.mt5.last_error()}")
        out = []
        for r in list(rates)[-MAX_BARS:]:  # the newest, up to the end of the range
            volume = int(r["real_volume"]) or int(r["tick_volume"])
            out.append({"t": int(r["time"]), "o": float(r["open"]), "h": float(r["high"]), "l": float(r["low"]), "c": float(r["close"]), "v": volume})
        return out

    def ticks_range(self, req: dict) -> list:
        """The trades of a past range, at most an hour and MAX_RANGE_TRADES of them."""
        symbol = self._symbol(req)
        start, end = int(req.get("from_ms", 0)), int(req.get("to_ms", 0))
        if start <= 0 or end <= start or end - start > MAX_TICK_RANGE_MS:
            raise BridgeError("bad range")
        ticks = self.mt5.copy_ticks_range(symbol, self._at(start / 1000), self._at(end / 1000), self.mt5.COPY_TICKS_TRADE)
        if ticks is None:
            raise BridgeError(f"no ticks: {self.mt5.last_error()}")
        out: list = []
        for t in ticks:
            ms = int(t["time_msc"])
            if not start <= ms < end:
                continue
            last, bid, ask, volume = float(t["last"]), float(t["bid"]), float(t["ask"]), int(t["volume"])
            # Trades alike in one millisecond make the same bars as one.
            if out and out[-1]["ms"] == ms and (out[-1]["last"], out[-1]["bid"], out[-1]["ask"]) == (last, bid, ask):
                out[-1]["v"] += volume
                continue
            if len(out) == MAX_RANGE_TRADES:
                break
            out.append({"ms": ms, "last": last, "bid": bid, "ask": ask, "v": volume})
        return out

    def positions(self, req: dict) -> int:
        symbol = self._symbol(req)
        found = self.mt5.positions_get(symbol=symbol)
        return 0 if found is None else len(found)

    def position(self, req: dict) -> dict:
        ticket = int(req.get("ticket", 0))
        if ticket <= 0:
            raise BridgeError("bad ticket")
        open_now = self.mt5.positions_get(ticket=ticket)
        if open_now:
            return {"open": True}
        deals = self.mt5.history_deals_get(position=ticket) or []
        exits = [d for d in deals if int(d.entry) == self.mt5.DEAL_ENTRY_OUT]
        if not exits:
            raise BridgeError(f"position {ticket} is neither open nor closed")
        last = exits[-1]
        reason = {self.mt5.DEAL_REASON_SL: "stop", self.mt5.DEAL_REASON_TP: "target"}.get(int(last.reason), "broker")
        return {"open": False, "price": float(last.price), "ms": int(last.time_msc), "reason": reason}

    def _require_live(self) -> None:
        if not self.live:
            raise BridgeError("orders are off: the bridge was not started with --live")

    def _send(self, request: dict) -> Any:
        result = self.mt5.order_send(request)
        if result is None:
            raise BridgeError(f"order not sent: {self.mt5.last_error()}")
        if result.retcode != self.mt5.TRADE_RETCODE_DONE:
            raise BridgeError(f"order refused: {result.retcode} {result.comment}")
        return result

    def open(self, req: dict) -> dict:
        self._require_live()
        symbol = self._symbol(req)
        side = req.get("side")
        volume = int(req.get("volume", 0))
        stop, target = int(req.get("stop_points", 0)), int(req.get("target_points", 0))
        if side not in ("buy", "sell") or not 1 <= volume <= MAX_VOLUME or stop <= 0 or target < 0:
            raise BridgeError("bad order")
        kind = self.mt5.ORDER_TYPE_BUY if side == "buy" else self.mt5.ORDER_TYPE_SELL
        result = self._send({
            "action": self.mt5.TRADE_ACTION_DEAL, "symbol": symbol, "volume": float(volume), "type": kind,
            "deviation": int(req.get("deviation", 10)), "magic": MAGIC, "comment": "winbot",
            "type_time": self.mt5.ORDER_TIME_DAY, "type_filling": self.mt5.ORDER_FILLING_RETURN,
        })
        ticket = int(result.order)
        found = self.mt5.positions_get(symbol=symbol) or []
        mine = [p for p in found if int(p.magic) == MAGIC]
        if mine:
            ticket = int(mine[-1].ticket)
        price = float(result.price) or float(mine[-1].price_open if mine else 0)
        sign = 1 if side == "buy" else -1
        # A target of 0 is none: the position exits at its stop, as it moves.
        sl, tp = price - sign * stop, (price + sign * target if target else 0.0)
        # B3 runs on exchange execution: the stop and target go on the
        # position once it is open, at their distance from the price filled.
        try:
            self._send({"action": self.mt5.TRADE_ACTION_SLTP, "symbol": symbol, "position": ticket, "sl": sl, "tp": tp, "magic": MAGIC})
        except BridgeError as err:
            # A position without its stop must not stay open.
            self._close(symbol, ticket, side, volume, int(req.get("deviation", 10)))
            raise BridgeError(f"stop not placed, position closed: {err}") from err
        return {"ticket": ticket, "price": price, "sl": sl, "tp": tp}

    def _close(self, symbol: str, ticket: int, side: str, volume: int, deviation: int) -> Any:
        kind = self.mt5.ORDER_TYPE_SELL if side == "buy" else self.mt5.ORDER_TYPE_BUY
        return self._send({
            "action": self.mt5.TRADE_ACTION_DEAL, "symbol": symbol, "volume": float(volume), "type": kind, "position": ticket,
            "deviation": deviation, "magic": MAGIC, "comment": "winbot close",
            "type_time": self.mt5.ORDER_TIME_DAY, "type_filling": self.mt5.ORDER_FILLING_RETURN,
        })

    def close(self, req: dict) -> dict:
        self._require_live()
        symbol = self._symbol(req)
        ticket = int(req.get("ticket", 0))
        found = self.mt5.positions_get(ticket=ticket)
        if not found:
            raise BridgeError(f"position {ticket} is not open")
        pos = found[0]
        side = "buy" if int(pos.type) == self.mt5.POSITION_TYPE_BUY else "sell"
        result = self._close(symbol, ticket, side, int(pos.volume), int(req.get("deviation", 10)))
        return {"price": float(result.price)}

    def reduce(self, req: dict) -> dict:
        """Close some contracts of a position, the partial, then move the stop
        of the rest. If the stop cannot move, the old one stays and holds."""
        self._require_live()
        symbol = self._symbol(req)
        ticket = int(req.get("ticket", 0))
        volume, sl = int(req.get("volume", 0)), float(req.get("sl", 0))
        found = self.mt5.positions_get(ticket=ticket)
        if not found:
            raise BridgeError(f"position {ticket} is not open")
        pos = found[0]
        if not 1 <= volume < int(pos.volume) or sl <= 0:
            raise BridgeError("bad partial")
        side = "buy" if int(pos.type) == self.mt5.POSITION_TYPE_BUY else "sell"
        result = self._close(symbol, ticket, side, volume, int(req.get("deviation", 10)))
        # The partial is done: an error now must not have it sent again.
        try:
            self._send({"action": self.mt5.TRADE_ACTION_SLTP, "symbol": symbol, "position": ticket, "sl": sl, "tp": float(pos.tp), "magic": MAGIC})
        except BridgeError as err:
            return {"price": float(result.price), "stop_moved": False, "error": str(err)}
        return {"price": float(result.price), "stop_moved": True}

    def add(self, req: dict) -> dict:
        """Add contracts to a position on its side, then move its stop. A
        netting account holds them in the same position, under one stop; if
        the stop cannot move, the old one stays and holds them all."""
        self._require_live()
        symbol = self._symbol(req)
        ticket = int(req.get("ticket", 0))
        volume, sl = int(req.get("volume", 0)), float(req.get("sl", 0))
        found = self.mt5.positions_get(ticket=ticket)
        if not found:
            raise BridgeError(f"position {ticket} is not open")
        pos = found[0]
        if not 1 <= volume <= MAX_VOLUME or sl <= 0:
            raise BridgeError("bad add")
        kind = self.mt5.ORDER_TYPE_BUY if int(pos.type) == self.mt5.POSITION_TYPE_BUY else self.mt5.ORDER_TYPE_SELL
        result = self._send({
            "action": self.mt5.TRADE_ACTION_DEAL, "symbol": symbol, "volume": float(volume), "type": kind,
            "deviation": int(req.get("deviation", 10)), "magic": MAGIC, "comment": "winbot add",
            "type_time": self.mt5.ORDER_TIME_DAY, "type_filling": self.mt5.ORDER_FILLING_RETURN,
        })
        # The contracts are in: an error now must not have them sent again.
        try:
            self._send({"action": self.mt5.TRADE_ACTION_SLTP, "symbol": symbol, "position": ticket, "sl": sl, "tp": float(pos.tp), "magic": MAGIC})
        except BridgeError as err:
            return {"price": float(result.price), "stop_moved": False, "error": str(err)}
        return {"price": float(result.price), "stop_moved": True}

    def move_stop(self, req: dict) -> dict:
        """Move the stop of a position, keeping its target."""
        self._require_live()
        symbol = self._symbol(req)
        ticket, sl = int(req.get("ticket", 0)), float(req.get("sl", 0))
        found = self.mt5.positions_get(ticket=ticket)
        if not found:
            raise BridgeError(f"position {ticket} is not open")
        if sl <= 0:
            raise BridgeError("bad stop")
        self._send({"action": self.mt5.TRADE_ACTION_SLTP, "symbol": symbol, "position": ticket, "sl": sl, "tp": float(found[0].tp), "magic": MAGIC})
        return {"sl": sl}


def serve(bridge: Bridge, stdin, stdout) -> None:
    for line in stdin:
        line = line.strip()
        if not line:
            continue
        req_id = None
        try:
            req = json.loads(line)
            if not isinstance(req, dict):
                raise BridgeError("a request is an object")
            req_id = req.get("id")
            answer = {"id": req_id, "ok": True, "result": bridge.handle(req)}
        except Exception as err:  # every failure goes back to the bot
            answer = {"id": req_id, "ok": False, "error": str(err)[:300]}
        stdout.write(json.dumps(answer) + "\n")
        stdout.flush()


def connect(mt5: Any, terminal: str, stdout) -> bool:
    """Opens the terminal, or tells the bot why not in an answer with no id."""
    ok = mt5.initialize(terminal) if terminal else mt5.initialize()
    if not ok:
        reason = (
            f"MetaTrader 5 did not connect: {mt5.last_error()}. "
            "open MetaTrader 5 and log in to your account, or set the terminal path in the app"
        )
        stdout.write(json.dumps({"id": None, "ok": False, "error": reason}) + "\n")
        stdout.flush()
    return bool(ok)


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--live", action="store_true", help="allow orders")
    parser.add_argument("--terminal", default="", help="terminal64.exe to open")
    args = parser.parse_args()
    import MetaTrader5 as mt5  # only on Windows, next to the terminal

    if not connect(mt5, args.terminal, sys.stdout):
        return 1
    try:
        serve(Bridge(mt5, args.live), sys.stdin, sys.stdout)
    finally:
        mt5.shutdown()
    return 0


if __name__ == "__main__":
    sys.exit(main())
