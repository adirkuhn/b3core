package market_test

import (
	"testing"
	"time"

	"github.com/adirkuhn/b3core/tools/winbot/domain/market"
)

var t0 = time.Date(2026, 12, 29, 13, 0, 0, 0, time.UTC) // 10:00 in Brasília

func tick(after time.Duration, last market.Points, volume int64) market.Tick {
	return market.Tick{At: t0.Add(after), Last: last, Bid: last - 5, Ask: last, Volume: volume}
}

func TestParseTimeframe(t *testing.T) {
	for _, name := range []string{"5s", "30s", "1m", "2m", "5m", "15m", "30m", "60m"} {
		frame, err := market.ParseTimeframe(name)
		if err != nil {
			t.Fatalf("ParseTimeframe(%q) error = %v", name, err)
		}
		if frame.String() != name {
			t.Errorf("String() = %q, want %q", frame.String(), name)
		}
	}
	if _, err := market.ParseTimeframe("3m"); err == nil {
		t.Error("ParseTimeframe(3m) error = nil, want unknown frame")
	}
	for i := 1; i < len(market.Frames); i++ {
		if market.Frames[i] >= market.Frames[i-1] {
			t.Errorf("frames %v are not the longest first", market.Frames)
		}
	}
}

func TestAggregatorBuildsBarsFromTicks(t *testing.T) {
	agg := market.NewAggregator(market.S5)
	if closed := agg.Add(tick(0, 130000, 2)); len(closed) != 0 {
		t.Fatalf("first tick closed %v", closed)
	}
	agg.Add(tick(time.Second, 130020, 1))
	agg.Add(tick(2*time.Second, 129990, 3))
	agg.Add(tick(4*time.Second, 130010, 1))
	closed := agg.Add(tick(6*time.Second, 130050, 1))
	if len(closed) != 1 {
		t.Fatalf("closed = %v, want one bar", closed)
	}
	want := market.Bar{Start: t0, Frame: market.S5, Open: 130000, High: 130020, Low: 129990, Close: 130010, Volume: 7}
	if closed[0] != want {
		t.Errorf("bar = %+v, want %+v", closed[0], want)
	}
	if got := agg.Current(); got.Open != 130050 || !got.Start.Equal(t0.Add(5*time.Second)) {
		t.Errorf("current = %+v", got)
	}
}

func TestAggregatorClosesOnTheClock(t *testing.T) {
	agg := market.NewAggregator(market.S30)
	agg.Add(tick(0, 130000, 1))
	if closed := agg.CloseUntil(t0.Add(29 * time.Second)); len(closed) != 0 {
		t.Fatalf("closed early: %v", closed)
	}
	// Ticks of MetaTrader 5 come a little late: the clock waits for them.
	if closed := agg.CloseUntil(t0.Add(30*time.Second + market.LateTicks - time.Millisecond)); len(closed) != 0 {
		t.Fatalf("closed before the late ticks: %v", closed)
	}
	closed := agg.CloseUntil(t0.Add(30*time.Second + market.LateTicks))
	if len(closed) != 1 || closed[0].Close != 130000 {
		t.Fatalf("closed = %v, want the bar of 10:00:00", closed)
	}
	if closed := agg.CloseUntil(t0.Add(time.Minute)); len(closed) != 0 {
		t.Errorf("closed an empty bucket: %v", closed)
	}
}

func TestAggregatorIgnoresOldTicks(t *testing.T) {
	agg := market.NewAggregator(market.M1)
	agg.Add(tick(70*time.Second, 130000, 1))
	if closed := agg.Add(tick(0, 120000, 1)); len(closed) != 0 {
		t.Fatalf("an old tick closed %v", closed)
	}
	if got := agg.Current(); got.Low != 130000 {
		t.Errorf("an old tick changed the bar: %+v", got)
	}
}

func TestSeriesKeepsTheLastBars(t *testing.T) {
	s := market.NewSeries(market.M1, 3)
	for i := range 5 {
		s.Append(market.Bar{Start: t0.Add(time.Duration(i) * time.Minute), Frame: market.M1, Close: market.Points(i)})
	}
	bars := s.Bars()
	if len(bars) != 3 || bars[0].Close != 2 || bars[2].Close != 4 {
		t.Errorf("bars = %v, want closes 2, 3, 4", bars)
	}
	// A bar of the same start replaces the last one, as when history and ticks meet.
	s.Append(market.Bar{Start: t0.Add(4 * time.Minute), Frame: market.M1, Close: 9})
	if bars := s.Bars(); len(bars) != 3 || bars[2].Close != 9 {
		t.Errorf("bars = %v, want the last replaced", bars)
	}
	s.Append(market.Bar{Start: t0, Frame: market.M1, Close: 1})
	if bars := s.Bars(); bars[2].Close != 9 {
		t.Errorf("an older bar was appended: %v", bars)
	}
}

func TestRoundToTick(t *testing.T) {
	tests := []struct{ in, down, up market.Points }{{130002, 130000, 130005}, {130005, 130005, 130005}, {130009, 130005, 130010}}
	for _, tt := range tests {
		if got := market.RoundDown(tt.in); got != tt.down {
			t.Errorf("RoundDown(%d) = %d, want %d", tt.in, got, tt.down)
		}
		if got := market.RoundUp(tt.in); got != tt.up {
			t.Errorf("RoundUp(%d) = %d, want %d", tt.in, got, tt.up)
		}
	}
}

// A tick of a bar the clock closed came too late: it never opens the bar
// again, which would replace the whole bar with what came late.
func TestALateTickNeverOpensAClosedBarAgain(t *testing.T) {
	agg := market.NewAggregator(market.M1)
	agg.Add(tick(0, 130000, 40000))
	agg.CloseUntil(t0.Add(time.Minute + market.LateTicks))
	if closed := agg.Add(tick(59*time.Second, 130100, 33)); len(closed) != 0 || !agg.Current().Start.IsZero() {
		t.Fatalf("a late tick opened a bar: closed %v, current %+v", closed, agg.Current())
	}
	agg.Add(tick(61*time.Second, 130200, 5))
	if got := agg.Current(); !got.Start.Equal(t0.Add(time.Minute)) || got.Volume != 5 {
		t.Errorf("current = %+v", got)
	}
}

func TestTheViewOfASeriesIsItsBarsWithoutACopyThatCannotGrowIntoThem(t *testing.T) {
	s := market.NewSeries(market.M1, 3)
	start := time.Date(2026, 12, 29, 13, 0, 0, 0, time.UTC)
	for i := range 3 {
		s.Append(market.Bar{Start: start.Add(time.Duration(i) * time.Minute), Frame: market.M1, Close: market.Points(i)})
	}
	v := s.View()
	if len(v) != 3 || &v[0] != &s.View()[0] {
		t.Fatalf("view = %+v", v)
	}
	if _ = append(v, market.Bar{Close: 99}); s.Len() != 3 || s.View()[2].Close != 2 {
		t.Error("an append to the view reached the series")
	}
}

// A trade recorded with its book can print outside it when the book is old,
// as in a fast move: an order at the market gets the worse of the two.
func TestAnOrderAtTheMarketGetsTheWorseOfTheBookAndTheLastTrade(t *testing.T) {
	cases := []struct {
		name      string
		tick      market.Tick
		buy, sell market.Points
	}{
		{"book of now", market.Tick{Last: 100, Bid: 95, Ask: 100}, 100, 95},
		{"old book under a rise", market.Tick{Last: 220, Bid: 95, Ask: 100}, 220, 95},
		{"old book over a fall", market.Tick{Last: 20, Bid: 95, Ask: 100}, 100, 20},
		{"no book", market.Tick{Last: 100}, 100, 100},
		{"no trade", market.Tick{Bid: 95, Ask: 100}, 100, 95},
	}
	for _, c := range cases {
		if got := c.tick.BuyPrice(); got != c.buy {
			t.Errorf("%s: buy %d, want %d", c.name, got, c.buy)
		}
		if got := c.tick.SellPrice(); got != c.sell {
			t.Errorf("%s: sell %d, want %d", c.name, got, c.sell)
		}
	}
}

func TestATickIsBookedWithBothSides(t *testing.T) {
	for _, c := range []struct {
		tick market.Tick
		want bool
	}{
		{market.Tick{Last: 100, Bid: 95, Ask: 100}, true},
		{market.Tick{Last: 100, Bid: 0, Ask: 100}, false},
		{market.Tick{Last: 100, Bid: 95}, false},
	} {
		if got := c.tick.Booked(); got != c.want {
			t.Errorf("%+v booked = %v", c.tick, got)
		}
	}
}
