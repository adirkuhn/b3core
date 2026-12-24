import io
import json
import unittest
import urllib.error

import collector

NOW = 1_766_419_500  # 2025-12-22T16:05:00Z, a multiple of five minutes


def rate(at, o=30.0, h=30.2, l=29.8, c=30.1, real=100, ticks=7):
    return {"time": at, "open": o, "high": h, "low": l, "close": c, "real_volume": real, "tick_volume": ticks}


class Response:
    def __init__(self, body):
        self.body = json.dumps(body).encode()

    def read(self):
        return self.body

    def __enter__(self):
        return self

    def __exit__(self, *_):
        return False


class Server:
    def __init__(self, tickers):
        self.tickers, self.requests = tickers, []

    def __call__(self, request, timeout):
        self.requests.append(request)
        if request.get_method() == "GET":
            return Response({"tickers": self.tickers})
        bars = json.loads(request.data)["bars"]
        return Response({"stored": len(bars), "ignored": 0, "notifications": 0})


class Terminal:
    def __init__(self, rates):
        self.rates_of, self.asked = rates, []

    def rates(self, ticker, count):
        self.asked.append((ticker, count))
        return self.rates_of.get(ticker, [])


class BarsTest(unittest.TestCase):
    def test_the_time_of_the_server_becomes_utc(self):
        server_time = NOW - 300 - 3 * 3600  # Brasília
        [bar] = collector.bars_of("PETR4", [rate(server_time)], -180, NOW)
        self.assertEqual(bar.at, NOW - 300)
        self.assertEqual(bar.payload()["at"], "2025-12-22T16:00:00Z")
        self.assertEqual(bar.volume, 100)

    def test_bars_that_b3core_refuses_are_left_out(self):
        rates = [
            rate(NOW + 300),  # in the future
            rate(NOW - 49 * 3600),  # too old
            rate(NOW - 299),  # not aligned
            rate(NOW, l=30.5),  # low above the open
            rate(NOW, o=0),  # no price
            rate(NOW, real=0),  # no real volume: the ticks count
        ]
        bars = collector.bars_of("PETR4", rates, 0, NOW)
        self.assertEqual([(b.at, b.volume) for b in bars], [(NOW, 7)])

    def test_a_push_holds_at_most_500_bars(self):
        self.assertEqual(collector.per_share(["A"] * 50), 10)
        self.assertEqual(collector.per_share(["A"]), 120)
        self.assertEqual(collector.per_share(["A"] * 600), 1)
        self.assertEqual(collector.per_share([]), 0)


class ClientTest(unittest.TestCase):
    def test_a_run_reads_the_shares_and_sends_their_bars(self):
        server = Server(["PETR4", "VALE3"])
        terminal = Terminal({"PETR4": [rate(NOW - 300), rate(NOW)], "VALE3": []})
        got = collector.collect(collector.Client("https://b3.example.com/", "b3k_secret", server), terminal, 0, NOW)
        self.assertEqual(got["stored"], 2)
        self.assertEqual(terminal.asked, [("PETR4", 120), ("VALE3", 120)])
        get, post = server.requests
        self.assertEqual(get.full_url, "https://b3.example.com/api/v1/realtime/tickers")
        self.assertEqual(post.full_url, "https://b3.example.com/api/v1/realtime/bars")
        self.assertEqual(post.get_header("Authorization"), "Bearer b3k_secret")
        sent = json.loads(post.data)["bars"]
        self.assertEqual(set(sent[0]), {"ticker", "at", "open", "high", "low", "close", "volume"})

    def test_no_bars_no_push(self):
        server = Server(["PETR4"])
        collector.collect(collector.Client("https://b3.example.com", "k", server), Terminal({}), 0, NOW)
        self.assertEqual(len(server.requests), 1)

    def test_an_error_names_the_code_but_not_the_key(self):
        def refuse(request, timeout):
            raise urllib.error.HTTPError(request.full_url, 403, "Forbidden", {}, io.BytesIO(b'{"code":"REALTIME_KEY_REQUIRED"}'))

        client = collector.Client("https://b3.example.com", "b3k_secret", refuse)
        with self.assertRaises(collector.CollectorError) as caught:
            client.tickers()
        self.assertIn("REALTIME_KEY_REQUIRED", str(caught.exception))
        self.assertNotIn("b3k_secret", str(caught.exception))

    def test_the_key_never_travels_in_clear(self):
        for url in ["http://b3.example.com", "ftp://b3.example.com", "https://user:pw@b3.example.com", "https://b3.example.com/?x=1", "https://"]:
            with self.assertRaises(collector.CollectorError, msg=url):
                collector.check_url(url)
        self.assertEqual(collector.check_url("http://127.0.0.1:18080/"), "http://127.0.0.1:18080")


if __name__ == "__main__":
    unittest.main()
