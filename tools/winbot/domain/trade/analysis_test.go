package trade_test

import (
	"math"
	"testing"
	"time"

	"github.com/adirkuhn/b3core/tools/winbot/domain/advice"
	"github.com/adirkuhn/b3core/tools/winbot/domain/market"
	"github.com/adirkuhn/b3core/tools/winbot/domain/risk"
	"github.com/adirkuhn/b3core/tools/winbot/domain/signal"
	"github.com/adirkuhn/b3core/tools/winbot/domain/trade"
)

func TestTrackKeepsTheExcursions(t *testing.T) {
	p := long() // entry 130000
	for _, bid := range []market.Points{130050, 129960, 130120, 130010} {
		p = p.Track(market.Tick{Bid: bid, Ask: bid + 5})
	}
	if p.MaxFavorable != 120 || p.MaxAdverse != 40 {
		t.Errorf("favorable %d adverse %d, want 120 and 40", p.MaxFavorable, p.MaxAdverse)
	}
	s := short() // entry 130000
	s = s.Track(market.Tick{Bid: 129900, Ask: 129910})
	if s.MaxFavorable != 90 || s.MaxAdverse != 0 {
		t.Errorf("short favorable %d adverse %d", s.MaxFavorable, s.MaxAdverse)
	}
}

func TestRMultiple(t *testing.T) {
	tr := trade.Trade{Position: trade.Position{Plan: risk.Plan{Risk: risk.Reais(100)}}, Net: -risk.Reais(50)}
	if got := tr.R(); math.Abs(got+0.5) > 1e-9 {
		t.Errorf("R() = %v, want -0.5", got)
	}
}

func closed(net risk.Money, reason trade.ExitReason, hour int, side signal.Direction, confidence int, fav, adv market.Points) trade.Trade {
	at := time.Date(2026, 12, 29, hour+3, 10, 0, 0, time.UTC) // hour in Brasília
	p := trade.Position{
		Plan:     risk.Plan{Side: side, Entry: 130000, Stop: 130000 - 100*market.Points(side), Contracts: 1, Risk: risk.Reais(20)},
		OpenedAt: at, MaxFavorable: fav, MaxAdverse: adv,
		Context: &trade.Context{Score: 100, Advice: &advice.Advice{Direction: side, Confidence: confidence}},
	}
	return trade.Trade{Position: p, ClosedAt: at.Add(10 * time.Minute), ExitReason: reason, Net: net}
}

func TestAnalyze(t *testing.T) {
	trades := []trade.Trade{
		closed(risk.Reais(60), trade.ExitTarget, 10, signal.Long, 92, 300, 30),
		closed(-risk.Reais(20), trade.ExitStop, 10, signal.Long, 81, 120, 100), // was 1.2R up first
		closed(-risk.Reais(20), trade.ExitStop, 14, signal.Short, 83, 10, 100),
	}
	a := trade.Analyze(trades, time.FixedZone("BRT", -3*3600))
	byReason := map[string]trade.Stats{}
	for _, g := range a.ByExit {
		byReason[g.Key] = g.Stats
	}
	if byReason["stop"].Trades != 2 || byReason["target"].Wins != 1 {
		t.Errorf("by exit = %+v", a.ByExit)
	}
	if len(a.ByHour) != 2 || a.ByHour[0].Key != "10h" || a.ByHour[0].Stats.Trades != 2 {
		t.Errorf("by hour = %+v", a.ByHour)
	}
	if len(a.ByConfidence) != 2 || a.ByConfidence[0].Key != "80-84%" || a.ByConfidence[0].Stats.Trades != 2 {
		t.Errorf("by confidence = %+v", a.ByConfidence)
	}
	if len(a.BySide) != 2 {
		t.Errorf("by side = %+v", a.BySide)
	}
	if a.LosersUpOneR != 1 {
		t.Errorf("losers up 1R = %d, want 1", a.LosersUpOneR)
	}
	// Losers went 1.2R and 0.1R in favour: 0.65R on average.
	if math.Abs(a.LoserFavorableR-0.65) > 1e-9 {
		t.Errorf("loser favorable = %v", a.LoserFavorableR)
	}
	if math.Abs(a.WinnerAdverseR-0.3) > 1e-9 {
		t.Errorf("winner adverse = %v", a.WinnerAdverseR)
	}
	if a.AverageMinutes != 10 {
		t.Errorf("minutes = %v", a.AverageMinutes)
	}
}
