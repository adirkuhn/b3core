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
