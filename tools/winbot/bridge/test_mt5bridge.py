import io
import json
import unittest
from types import SimpleNamespace as NS

import mt5bridge


class FakeMT5:
    TIMEFRAME_M1, TIMEFRAME_M2, TIMEFRAME_M5, TIMEFRAME_M15, TIMEFRAME_M30, TIMEFRAME_H1 = 1, 2, 5, 15, 30, 60
    COPY_TICKS_ALL, COPY_TICKS_TRADE = 1, 2
    DEAL_ENTRY_OUT = 1
    DEAL_REASON_SL, DEAL_REASON_TP = 4, 5
    ORDER_TYPE_BUY, ORDER_TYPE_SELL = 0, 1
    POSITION_TYPE_BUY = 0
    TRADE_ACTION_DEAL, TRADE_ACTION_SLTP = 1, 6
    ORDER_TIME_DAY, ORDER_FILLING_RETURN = 1, 2
    TRADE_RETCODE_DONE = 10009

    def __init__(self):
        self.sent = []
        self.refuse_sltp = False
        self.open_positions = []
        self.deals = []

    def symbol_select(self, symbol, _on):
        return symbol.startswith("WIN")

    def account_info(self):
        return NS(trade_mode=0, trade_allowed=True)

    def terminal_info(self):
        return NS(trade_allowed=True)

    def last_error(self):
        return (1, "error")

    def copy_rates_from_pos(self, _symbol, frame, start, count):
        assert start == 1
        return [{"time": 1000 * frame, "open": 1.0, "high": 2.0, "low": 0.5, "close": 1.5, "real_volume": 0, "tick_volume": 7}][:count]

    def copy_ticks_from(self, _symbol, since, _count, _flags):
        return [
            {"time_msc": int(since * 1000) - 1, "last": 1, "bid": 1, "ask": 1, "volume": 1},
            {"time_msc": int(since * 1000), "last": 130000, "bid": 129995, "ask": 130000, "volume": 2},
        ]

    def copy_rates_range(self, _symbol, frame, start, end):
        return [{"time": int(start.timestamp()) + 60 * i, "open": 1.0, "high": 2.0, "low": 0.5, "close": 1.5, "real_volume": 3, "tick_volume": 7}
                for i in range(int((end - start).total_seconds()) // 60)]

    def copy_ticks_range(self, _symbol, start, end, flags):
        self.tick_flags = flags
        first = int(start.timestamp() * 1000)
        return [{"time_msc": first + i, "last": 130000, "bid": 129995, "ask": 130000, "volume": 1}
                for i in range(int((end - start).total_seconds() * 1000))][:10]

    def positions_get(self, symbol=None, ticket=None):
        if ticket is not None:
            return [p for p in self.open_positions if p.ticket == ticket]
        return list(self.open_positions)

    def history_deals_get(self, position):
        return [d for d in self.deals if d.position_id == position]

    def order_send(self, request):
        self.sent.append(request)
        if request["action"] == self.TRADE_ACTION_SLTP and self.refuse_sltp:
            return NS(retcode=10016, comment="invalid stops", price=0, order=0)
        if request["action"] == self.TRADE_ACTION_DEAL and "position" not in request:
            self.open_positions.append(NS(ticket=77, magic=mt5bridge.MAGIC, price_open=130010, type=0, volume=request["volume"]))
        return NS(retcode=self.TRADE_RETCODE_DONE, comment="done", price=130010.0, order=55)


def call(bridge, **req):
    out = io.StringIO()
    mt5bridge.serve(bridge, io.StringIO(json.dumps({"id": 1, **req}) + "\n"), out)
    return json.loads(out.getvalue())


class BridgeTest(unittest.TestCase):
    def test_hello(self):
        got = call(mt5bridge.Bridge(FakeMT5(), live=False), op="hello")
        self.assertTrue(got["ok"])
        self.assertEqual(got["result"], {"account_mode": "demo", "trade_allowed": True, "live": False})

    def test_bars_use_real_volume_or_ticks(self):
        got = call(mt5bridge.Bridge(FakeMT5(), live=False), op="bars", symbol="WING27", frame="5m", count=10)
        self.assertEqual(got["result"], [{"t": 5000, "o": 1.0, "h": 2.0, "l": 0.5, "c": 1.5, "v": 7}])

    def test_bars_of_two_minutes(self):
        got = call(mt5bridge.Bridge(FakeMT5(), live=False), op="bars", symbol="WING27", frame="2m", count=10)
        self.assertEqual(got["result"][0]["t"], 2000)

    def test_ticks_since(self):
        got = call(mt5bridge.Bridge(FakeMT5(), live=False), op="ticks", symbol="WING27", since_ms=5000)
        self.assertEqual(got["result"], [{"ms": 5000, "last": 130000.0, "bid": 129995.0, "ask": 130000.0, "v": 2}])

    def test_bars_and_trades_of_a_range(self):
        fake = FakeMT5()
        bridge = mt5bridge.Bridge(fake, live=False)
        got = call(bridge, op="rates_range", symbol="WING27", frame="1m", from_s=1_800_000_000, to_s=1_800_000_180)
        self.assertEqual([b["t"] for b in got["result"]], [1_800_000_000, 1_800_000_060, 1_800_000_120])
        self.assertEqual(got["result"][0]["v"], 3)
        got = call(bridge, op="ticks_range", symbol="WING27", from_ms=1_800_000_000_000, to_ms=1_800_000_000_004)
        self.assertEqual([t["ms"] for t in got["result"]], [1_800_000_000_000, 1_800_000_000_001, 1_800_000_000_002, 1_800_000_000_003])
        self.assertEqual(fake.tick_flags, fake.COPY_TICKS_TRADE)
        for req in ({"op": "rates_range", "symbol": "WING27", "frame": "1m", "from_s": 10, "to_s": 5},
                    {"op": "ticks_range", "symbol": "WING27", "from_ms": 0, "to_ms": 24 * 3600 * 1000}):
            self.assertFalse(call(bridge, **req)["ok"], req)

    def test_a_long_range_keeps_its_newest_bars(self):
        got = call(mt5bridge.Bridge(FakeMT5(), live=False), op="rates_range", symbol="WING27", frame="1m", from_s=1_800_000_000, to_s=1_800_000_000 + 60 * 2500)
        bars = got["result"]
        self.assertEqual(len(bars), mt5bridge.MAX_BARS)
        self.assertEqual(bars[-1]["t"], 1_800_000_000 + 60 * 2499)

    def test_trades_alike_in_the_same_millisecond_are_one(self):
        mt5 = FakeMT5()
        mt5.copy_ticks_range = lambda *_: [
            {"time_msc": 5, "last": 1, "bid": 1, "ask": 2, "volume": 2},
            {"time_msc": 5, "last": 1, "bid": 1, "ask": 2, "volume": 3},
            {"time_msc": 5, "last": 2, "bid": 1, "ask": 2, "volume": 1},
            {"time_msc": 6, "last": 2, "bid": 1, "ask": 2, "volume": 1},
        ]
        got = call(mt5bridge.Bridge(mt5, live=False), op="ticks_range", symbol="WING27", from_ms=1, to_ms=10)
        self.assertEqual([(t["ms"], t["last"], t["v"]) for t in got["result"]], [(5, 1.0, 5), (5, 2.0, 1), (6, 2.0, 1)])

    def test_bad_input(self):
        bridge = mt5bridge.Bridge(FakeMT5(), live=True)
        for req in ({"op": "bars", "symbol": "WIN;rm", "frame": "1m"}, {"op": "bars", "symbol": "PETR4", "frame": "1m"},
                    {"op": "bars", "symbol": "WING27", "frame": "3m"}, {"op": "nope"},
                    {"op": "open", "symbol": "WING27", "side": "buy", "volume": 1000, "stop_points": 50, "target_points": 150}):
            got = call(bridge, **req)
            self.assertFalse(got["ok"], req)
        out = io.StringIO()
        mt5bridge.serve(bridge, io.StringIO("not json\n[1]\n"), out)
        self.assertEqual([json.loads(l)["ok"] for l in out.getvalue().splitlines()], [False, False])

    def test_orders_need_live(self):
        mt5 = FakeMT5()
        got = call(mt5bridge.Bridge(mt5, live=False), op="open", symbol="WING27", side="buy", volume=1, stop_points=50, target_points=150)
        self.assertFalse(got["ok"])
        self.assertIn("--live", got["error"])
        self.assertEqual(mt5.sent, [])

    def test_open_places_stop_and_target_from_the_fill(self):
        mt5 = FakeMT5()
        got = call(mt5bridge.Bridge(mt5, live=True), op="open", symbol="WING27", side="buy", volume=2, stop_points=50, target_points=150)
        self.assertTrue(got["ok"], got)
        self.assertEqual(got["result"], {"ticket": 77, "price": 130010.0, "sl": 129960.0, "tp": 130160.0})
        deal, sltp = mt5.sent
        self.assertEqual((deal["type"], deal["volume"], deal["magic"]), (0, 2.0, mt5bridge.MAGIC))
        self.assertEqual((sltp["position"], sltp["sl"], sltp["tp"]), (77, 129960.0, 130160.0))

    def test_open_without_a_target_places_only_the_stop(self):
        mt5 = FakeMT5()
        got = call(mt5bridge.Bridge(mt5, live=True), op="open", symbol="WING27", side="buy", volume=1, stop_points=50, target_points=0)
        self.assertTrue(got["ok"], got)
        self.assertEqual((got["result"]["sl"], got["result"]["tp"]), (129960.0, 0.0))
        self.assertEqual(mt5.sent[-1]["tp"], 0.0)

    def test_open_refuses_a_negative_target(self):
        mt5 = FakeMT5()
        got = call(mt5bridge.Bridge(mt5, live=True), op="open", symbol="WING27", side="buy", volume=1, stop_points=50, target_points=-1)
        self.assertFalse(got["ok"])
        self.assertEqual(mt5.sent, [])

    def test_open_closes_when_the_stop_fails(self):
        mt5 = FakeMT5()
        mt5.refuse_sltp = True
        got = call(mt5bridge.Bridge(mt5, live=True), op="open", symbol="WING27", side="sell", volume=1, stop_points=50, target_points=150)
        self.assertFalse(got["ok"])
        self.assertIn("position closed", got["error"])
        close = mt5.sent[-1]
        self.assertEqual((close["position"], close["type"]), (77, mt5.ORDER_TYPE_BUY))

    def test_position_closed_by_its_stop(self):
        mt5 = FakeMT5()
        mt5.deals = [NS(position_id=9, entry=0, reason=0, price=1, time_msc=1), NS(position_id=9, entry=1, reason=4, price=129900.0, time_msc=99)]
        got = call(mt5bridge.Bridge(mt5, live=False), op="position", ticket=9)
        self.assertEqual(got["result"], {"open": False, "price": 129900.0, "ms": 99, "reason": "stop"})

    def test_close(self):
        mt5 = FakeMT5()
        mt5.open_positions = [NS(ticket=5, magic=mt5bridge.MAGIC, price_open=1, type=1, volume=3.0)]
        got = call(mt5bridge.Bridge(mt5, live=True), op="close", symbol="WING27", ticket=5)
        self.assertTrue(got["ok"], got)
        self.assertEqual((mt5.sent[0]["type"], mt5.sent[0]["volume"], mt5.sent[0]["position"]), (mt5.ORDER_TYPE_BUY, 3.0, 5))


    def test_reduce_closes_some_contracts_and_moves_the_stop(self):
        mt5 = FakeMT5()
        mt5.open_positions = [NS(ticket=5, magic=mt5bridge.MAGIC, price_open=130000, type=0, volume=2.0, tp=130170.0)]
        bridge = mt5bridge.Bridge(mt5, live=True)
        got = call(bridge, op="reduce", symbol="WING27", ticket=5, volume=1, sl=130005)
        self.assertTrue(got["ok"], got)
        close, sltp = mt5.sent
        self.assertEqual((close["type"], close["volume"], close["position"]), (mt5.ORDER_TYPE_SELL, 1.0, 5))
        self.assertEqual((sltp["action"], sltp["position"], sltp["sl"], sltp["tp"]), (mt5.TRADE_ACTION_SLTP, 5, 130005.0, 130170.0))
        self.assertEqual(got["result"], {"price": 130010.0, "stop_moved": True})
        for req in ({"volume": 2, "sl": 130005}, {"volume": 0, "sl": 130005}, {"volume": 1, "sl": 0}):
            self.assertFalse(call(bridge, op="reduce", symbol="WING27", ticket=5, **req)["ok"], req)
        self.assertFalse(call(mt5bridge.Bridge(mt5, live=False), op="reduce", symbol="WING27", ticket=5, volume=1, sl=130005)["ok"])
        self.assertFalse(call(bridge, op="reduce", symbol="WING27", ticket=9, volume=1, sl=130005)["ok"])

    def test_move_stop_keeps_the_target(self):
        mt5 = FakeMT5()
        mt5.open_positions = [NS(ticket=5, magic=mt5bridge.MAGIC, price_open=130000, type=0, volume=1.0, tp=130300.0)]
        bridge = mt5bridge.Bridge(mt5, live=True)
        got = call(bridge, op="move_stop", symbol="WING27", ticket=5, sl=130100)
        self.assertTrue(got["ok"], got)
        self.assertEqual([(r["action"], r["position"], r["sl"], r["tp"]) for r in mt5.sent], [(mt5.TRADE_ACTION_SLTP, 5, 130100.0, 130300.0)])
        for req in ({"ticket": 5, "sl": 0}, {"ticket": 9, "sl": 130100}):
            self.assertFalse(call(bridge, op="move_stop", symbol="WING27", **req)["ok"], req)
        self.assertFalse(call(mt5bridge.Bridge(mt5, live=False), op="move_stop", symbol="WING27", ticket=5, sl=130100)["ok"])

    def test_add_buys_more_on_the_side_of_the_position_and_moves_its_stop(self):
        mt5 = FakeMT5()
        mt5.open_positions = [NS(ticket=5, magic=mt5bridge.MAGIC, price_open=130000, type=0, volume=1.0, tp=0.0)]
        bridge = mt5bridge.Bridge(mt5, live=True)
        got = call(bridge, op="add", symbol="WING27", ticket=5, volume=1, sl=129950)
        self.assertTrue(got["ok"], got)
        deal, sltp = mt5.sent
        self.assertEqual((deal["action"], deal["type"], deal["volume"]), (mt5.TRADE_ACTION_DEAL, mt5.ORDER_TYPE_BUY, 1.0))
        self.assertNotIn("position", deal)
        self.assertEqual((sltp["action"], sltp["position"], sltp["sl"], sltp["tp"]), (mt5.TRADE_ACTION_SLTP, 5, 129950.0, 0.0))
        self.assertEqual(got["result"], {"price": 130010.0, "stop_moved": True})
        for req in ({"volume": 0, "sl": 129950}, {"volume": mt5bridge.MAX_VOLUME + 1, "sl": 129950}, {"volume": 1, "sl": 0}):
            self.assertFalse(call(bridge, op="add", symbol="WING27", ticket=5, **req)["ok"], req)
        self.assertFalse(call(mt5bridge.Bridge(mt5, live=False), op="add", symbol="WING27", ticket=5, volume=1, sl=129950)["ok"])
        self.assertFalse(call(bridge, op="add", symbol="WING27", ticket=9, volume=1, sl=129950)["ok"])

    def test_add_to_a_short_sells(self):
        mt5 = FakeMT5()
        mt5.open_positions = [NS(ticket=5, magic=mt5bridge.MAGIC, price_open=130000, type=1, volume=1.0, tp=0.0)]
        got = call(mt5bridge.Bridge(mt5, live=True), op="add", symbol="WING27", ticket=5, volume=1, sl=130050)
        self.assertTrue(got["ok"], got)
        self.assertEqual(mt5.sent[0]["type"], mt5.ORDER_TYPE_SELL)

    def test_reduce_keeps_the_old_stop_when_the_new_one_is_refused(self):
        mt5 = FakeMT5()
        mt5.refuse_sltp = True
        mt5.open_positions = [NS(ticket=5, magic=mt5bridge.MAGIC, price_open=130000, type=0, volume=2.0, tp=130170.0)]
        got = call(mt5bridge.Bridge(mt5, live=True), op="reduce", symbol="WING27", ticket=5, volume=1, sl=130005)
        self.assertTrue(got["ok"], got)
        self.assertEqual((got["result"]["stop_moved"], got["result"]["error"]), (False, "order refused: 10016 invalid stops"))


if __name__ == "__main__":
    unittest.main()


class StartTest(unittest.TestCase):
    def test_initialize_with_and_without_path(self):
        calls = []

        class T:
            def initialize(self, *args, **kw):
                calls.append((args, kw))
                return False

            def last_error(self):
                return (-6, "Terminal: Authorization failed")

        out = io.StringIO()
        self.assertFalse(mt5bridge.connect(T(), "", out))
        self.assertFalse(mt5bridge.connect(T(), r"C:\MT5\terminal64.exe", out))
        self.assertEqual(calls, [((), {}), ((r"C:\MT5\terminal64.exe",), {})])
        first = json.loads(out.getvalue().splitlines()[0])
        self.assertIsNone(first["id"])
        self.assertIn("Authorization failed", first["error"])
        self.assertIn("open MetaTrader 5", first["error"])
