package mt5_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/adirkuhn/b3core/tools/winbot/domain/market"
	"github.com/adirkuhn/b3core/tools/winbot/domain/risk"
	"github.com/adirkuhn/b3core/tools/winbot/domain/signal"
	"github.com/adirkuhn/b3core/tools/winbot/domain/trade"
	"github.com/adirkuhn/b3core/tools/winbot/infrastructure/mt5"
)

// scripted answers each op with the next of its results.
type scripted struct {
	results map[string][]string
	calls   []map[string]any
}

func (s *scripted) Call(_ context.Context, op string, args map[string]any, out any) error {
	args["op"] = op
	s.calls = append(s.calls, args)
	r := s.results[op]
	if len(r) == 0 {
		return nil
	}
	s.results[op] = r[1:]
	return json.Unmarshal([]byte(r[0]), out)
}

type clock struct{ now time.Time }

func (c clock) Now() time.Time { return c.now }

var now = time.Date(2026, 12, 29, 14, 0, 0, 0, time.UTC) // 11:00 in Brasília

func TestHistoryTurnsServerTimeIntoUTC(t *testing.T) {
	// 10:55 on the server is 13:55 UTC.
	server := time.Date(2026, 12, 29, 10, 55, 0, 0, time.UTC).Unix()
	s := &scripted{results: map[string][]string{"bars": {
		`[{"t":` + itoa(server) + `,"o":130000.0,"h":130020.0,"l":129990.0,"c":130010.0,"v":42},{"t":1,"o":5,"h":1,"l":9,"c":5,"v":1}]`,
	}}}
	f := mt5.NewFeed(s, clock{now}, mt5.DefaultServerOffset, 30*time.Minute)
	bars, err := f.History(context.Background(), "WING27", market.M5, 10)
	if err != nil || len(bars) != 1 {
		t.Fatalf("History() = %v, %v", bars, err)
	}
	want := market.Bar{Start: time.Date(2026, 12, 29, 13, 55, 0, 0, time.UTC), Frame: market.M5, Open: 130000, High: 130020, Low: 129990, Close: 130010, Volume: 42}
	if bars[0] != want {
		t.Errorf("bar = %+v, want %+v", bars[0], want)
	}
	if s.calls[0]["frame"] != "5m" || s.calls[0]["count"] != 10 {
		t.Errorf("call = %v", s.calls[0])
	}
}

func itoa(n int64) string { b, _ := json.Marshal(n); return string(b) }

func TestTicksReadsOnceEach(t *testing.T) {
	serverNow := now.Add(mt5.DefaultServerOffset)
	ms := serverNow.UnixMilli()
	tick := func(at int64, last, bid, ask float64) string {
		b, _ := json.Marshal(map[string]any{"ms": at, "last": last, "bid": bid, "ask": ask, "v": 1})
		return string(b)
	}
	s := &scripted{results: map[string][]string{"ticks": {
		"[" + tick(ms-1000, 130000, 129995, 130000) + "," + tick(ms, 130005, 130000, 130005) + "," + tick(ms, 0, 130005, 130010) + "]",
		// The terminal repeats the ticks at the cursor.
		"[" + tick(ms, 130005, 130000, 130005) + "," + tick(ms, 0, 130005, 130010) + "," + tick(ms+500, 130010, 130005, 130010) + "]",
	}}}
	f := mt5.NewFeed(s, clock{now}, mt5.DefaultServerOffset, 30*time.Minute)
	first, err := f.Ticks(context.Background(), "WING27")
	if err != nil || len(first) != 3 {
		t.Fatalf("Ticks() = %v, %v", first, err)
	}
	if first[2].Last != 130005 || first[2].Ask != 130010 {
		t.Errorf("quote tick = %+v, want the last carried", first[2])
	}
	if !first[1].At.Equal(now) {
		t.Errorf("tick time = %s, want %s", first[1].At, now)
	}
	if since := s.calls[0]["since_ms"].(int64); since != serverNow.Add(-30*time.Minute).UnixMilli() {
		t.Errorf("first since = %d", since)
	}
	second, _ := f.Ticks(context.Background(), "WING27")
	if len(second) != 1 || second[0].Last != 130010 {
		t.Errorf("second = %+v, want only the new tick", second)
	}
}

func TestBroker(t *testing.T) {
	s := &scripted{results: map[string][]string{
		"open":      {`{"ticket":77,"price":130010.0}`},
		"close":     {`{"price":130100.0}`},
		"position":  {`{"open":true}`, `{"open":false,"price":129960.0,"ms":` + itoa(now.Add(mt5.DefaultServerOffset).UnixMilli()) + `,"reason":"stop"}`},
		"positions": {`2`},
	}}
	b := mt5.NewBroker(s, mt5.DefaultServerOffset, 10, 0)
	ctx := context.Background()
	plan := risk.Plan{Side: signal.Long, Entry: 130000, Stop: 129950, Target: 130150, Contracts: 3}
	fill, err := b.Open(ctx, "WING27", plan, market.Tick{At: now})
	if err != nil || fill.ID != "77" || fill.Price != 130010 {
		t.Fatalf("Open() = %+v, %v", fill, err)
	}
	if c := s.calls[0]; c["side"] != "buy" || c["volume"] != 3 || c["stop_points"] != market.Points(50) || c["target_points"] != market.Points(150) {
		t.Errorf("open call = %v", c)
	}
	pos := trade.Position{ID: "77", Symbol: "WING27", Plan: plan}
	if _, _, ok, _ := b.Exited(ctx, pos, market.Tick{}); ok {
		t.Error("exited while open")
	}
	exit, why, ok, err := b.Exited(ctx, pos, market.Tick{})
	if err != nil || !ok || why != trade.ExitStop || exit.Price != 129960 || !exit.At.Equal(now) {
		t.Errorf("Exited() = %+v %s %v %v", exit, why, ok, err)
	}
	if fill, err := b.Close(ctx, pos, market.Tick{At: now}); err != nil || fill.Price != 130100 {
		t.Errorf("Close() = %+v %v", fill, err)
	}
	if n, err := b.Positions(ctx, "WING27"); err != nil || n != 2 {
		t.Errorf("Positions() = %d %v", n, err)
	}
}

func TestTheBarsAndTradesOfARangeAreReadOnTheClockOfTheServer(t *testing.T) {
	from, to := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC), time.Date(2026, 12, 1, 13, 0, 0, 0, time.UTC)
	server := from.Add(mt5.DefaultServerOffset) // 09:00 on the server
	s := &scripted{results: map[string][]string{
		"rates_range": {`[{"t":` + itoa(server.Unix()) + `,"o":130000.0,"h":130020.0,"l":129990.0,"c":130010.0,"v":42}]`},
		"ticks_range": {`[{"ms":` + itoa(server.UnixMilli()+5) + `,"last":130000.0,"bid":129995.0,"ask":130000.0,"v":3},{"ms":1,"last":-1,"bid":1,"ask":1,"v":1}]`},
	}}
	f := mt5.NewFeed(s, clock{now}, mt5.DefaultServerOffset, 30*time.Minute)
	bars, err := f.RangeBars(context.Background(), "WINZ26", market.M1, from, to)
	if err != nil || len(bars) != 1 || !bars[0].Start.Equal(from) || bars[0].Volume != 42 {
		t.Fatalf("RangeBars() = %+v, %v", bars, err)
	}
	if s.calls[0]["from_s"] != server.Unix() || s.calls[0]["to_s"] != to.Add(mt5.DefaultServerOffset).Unix() || s.calls[0]["frame"] != "1m" {
		t.Errorf("call = %v", s.calls[0])
	}
	ticks, err := f.RangeTrades(context.Background(), "WINZ26", from, to)
	if err != nil || len(ticks) != 1 || !ticks[0].At.Equal(from.Add(5*time.Millisecond)) || ticks[0].Volume != 3 {
		t.Fatalf("RangeTrades() = %+v, %v", ticks, err)
	}
	if s.calls[1]["from_ms"] != server.UnixMilli() {
		t.Errorf("call = %v", s.calls[1])
	}
}

func TestTheBrokerTakesThePartialAndTellsAStopThatDidNotMove(t *testing.T) {
	s := &scripted{results: map[string][]string{"reduce": {`{"price":130090.0,"stop_moved":true}`, `{"price":130085.0,"stop_moved":false,"error":"invalid stops"}`}}}
	b := mt5.NewBroker(s, mt5.DefaultServerOffset, 10, 0)
	pos := trade.Position{ID: "77", Symbol: "WING27", Plan: risk.Plan{Side: signal.Long, Entry: 130000, Contracts: 2}}
	fill, err := b.Reduce(context.Background(), pos, 1, 130005, market.Tick{At: now})
	if err != nil || fill.Price != 130090 || !fill.At.Equal(now) {
		t.Fatalf("Reduce() = %+v, %v", fill, err)
	}
	if c := s.calls[0]; c["ticket"] != int64(77) || c["volume"] != 1 || c["sl"] != market.Points(130005) || c["symbol"] != "WING27" {
		t.Errorf("call = %v", c)
	}
	// The contracts closed: the partial is a fill, and the old stop holds.
	fill, err = b.Reduce(context.Background(), pos, 1, 130005, market.Tick{At: now})
	if err != nil || fill.Price != 130085 || fill.Note == "" {
		t.Errorf("Reduce() = %+v, %v, want the fill and a note of the stop", fill, err)
	}
}

func TestTheBrokerMovesTheStop(t *testing.T) {
	s := &scripted{results: map[string][]string{"move_stop": {`{"sl":130100.0}`}}}
	b := mt5.NewBroker(s, mt5.DefaultServerOffset, 10, 0)
	pos := trade.Position{ID: "77", Symbol: "WING27"}
	if err := b.MoveStop(context.Background(), pos, 130100); err != nil {
		t.Fatal(err)
	}
	if c := s.calls[0]; c["ticket"] != int64(77) || c["sl"] != market.Points(130100) || c["symbol"] != "WING27" {
		t.Errorf("call = %v", c)
	}
}

func TestTheBrokerAddsContractsAndTellsAStopThatDidNotMove(t *testing.T) {
	s := &scripted{results: map[string][]string{"add": {`{"price":130105.0,"stop_moved":true}`, `{"price":130110.0,"stop_moved":false,"error":"invalid stops"}`}}}
	b := mt5.NewBroker(s, mt5.DefaultServerOffset, 10, 0)
	pos := trade.Position{ID: "77", Symbol: "WING27", Plan: risk.Plan{Side: signal.Long, Entry: 130000, Contracts: 1}}
	fill, err := b.Add(context.Background(), pos, 1, 129950, market.Tick{At: now})
	if err != nil || fill.Price != 130105 || fill.ID != "77" || !fill.At.Equal(now) || fill.Note != "" {
		t.Fatalf("Add() = %+v, %v", fill, err)
	}
	if c := s.calls[0]; c["ticket"] != int64(77) || c["volume"] != 1 || c["sl"] != market.Points(129950) || c["symbol"] != "WING27" || c["deviation"] != 10 {
		t.Errorf("call = %v", c)
	}
	fill, err = b.Add(context.Background(), pos, 1, 129950, market.Tick{At: now})
	if err != nil || fill.Price != 130110 || fill.Note == "" {
		t.Errorf("Add() = %+v, %v, want the fill and a note of the stop", fill, err)
	}
}
