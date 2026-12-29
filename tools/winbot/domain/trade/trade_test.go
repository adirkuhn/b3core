package trade_test

import (
	"math"
	"testing"
	"time"

	"github.com/adirkuhn/b3core/tools/winbot/domain/market"
	"github.com/adirkuhn/b3core/tools/winbot/domain/risk"
	"github.com/adirkuhn/b3core/tools/winbot/domain/signal"
	"github.com/adirkuhn/b3core/tools/winbot/domain/trade"
)

var t0 = time.Date(2026, 12, 29, 13, 0, 0, 0, time.UTC)

func long() trade.Position {
	return trade.Position{Plan: risk.Plan{Side: signal.Long, Entry: 130000, Stop: 129900, Target: 130300, Contracts: 2}, OpenedAt: t0}
}

func short() trade.Position {
	return trade.Position{Plan: risk.Plan{Side: signal.Short, Entry: 130000, Stop: 130100, Target: 129700, Contracts: 2}, OpenedAt: t0}
}

func q(bid, ask market.Points) market.Tick {
	return market.Tick{At: t0.Add(time.Minute), Bid: bid, Ask: ask, Last: bid}
}

func TestSimulatedExits(t *testing.T) {
	tests := []struct {
		name   string
		pos    trade.Position
		tick   market.Tick
		exit   market.Points
		reason trade.ExitReason
		closed bool
	}{
		{"long holds", long(), q(130000, 130005), 0, "", false},
		{"long stop", long(), q(129900, 129905), 129895, trade.ExitStop, true},
		{"long gap through the stop", long(), q(129850, 129855), 129845, trade.ExitStop, true},
		{"long target", long(), q(130300, 130305), 130300, trade.ExitTarget, true},
		{"short holds", short(), q(129995, 130000), 0, "", false},
		{"short stop", short(), q(130095, 130100), 130105, trade.ExitStop, true},
		{"short target", short(), q(129695, 129700), 129700, trade.ExitTarget, true},
	}
	for _, tt := range tests {
		exit, reason, closed := tt.pos.SimulatedExit(tt.tick, 5)
		if closed != tt.closed || exit != tt.exit || reason != tt.reason {
			t.Errorf("%s: SimulatedExit() = %d %q %v, want %d %q %v", tt.name, exit, reason, closed, tt.exit, tt.reason, tt.closed)
		}
	}
}

func TestOpenResult(t *testing.T) {
	// Long 2 at 130000, bid 130050: 50 points × R$0,20 × 2 less 2 × 2 × R$0,25.
	got := long().OpenResult(q(130050, 130055), risk.Cents(25))
	if want := risk.Cents(2000 - 100); got != want {
		t.Errorf("OpenResult() = %v, want %v", got, want)
	}
}

func TestClose(t *testing.T) {
	tr := long().Close(t0.Add(time.Hour), 130300, trade.ExitTarget, risk.Cents(25))
	if tr.Net != risk.Cents(12000-100) || tr.ExitReason != trade.ExitTarget || !tr.Win() {
		t.Errorf("Close() = %+v", tr)
	}
}

func TestStats(t *testing.T) {
	trades := []trade.Trade{{Net: risk.Reais(300)}, {Net: -risk.Reais(100)}, {Net: -risk.Reais(100)}, {Net: risk.Reais(300)}, {Net: -risk.Reais(100)}}
	s := trade.Summarize(trades)
	if s.Trades != 5 || s.Wins != 2 || s.Losses != 3 {
		t.Fatalf("Summarize() = %+v", s)
	}
	if s.Net != risk.Reais(300) || s.GrossProfit != risk.Reais(600) || s.GrossLoss != risk.Reais(300) {
		t.Errorf("money = %+v", s)
	}
	if s.AverageWin != risk.Reais(300) || s.AverageLoss != risk.Reais(100) {
		t.Errorf("averages = %v %v", s.AverageWin, s.AverageLoss)
	}
	if math.Abs(s.WinRate-40) > 1e-9 || math.Abs(s.LossRate-60) > 1e-9 {
		t.Errorf("rates = %v %v", s.WinRate, s.LossRate)
	}
	if math.Abs(s.ProfitFactor-2) > 1e-9 || math.Abs(s.Payoff-3) > 1e-9 {
		t.Errorf("factor %v payoff %v", s.ProfitFactor, s.Payoff)
	}
	// Peak R$300, then down to R$100: R$200 of drawdown.
	if s.MaxDrawdown != risk.Reais(200) || s.Best != risk.Reais(300) || s.Worst != -risk.Reais(100) {
		t.Errorf("drawdown %v best %v worst %v", s.MaxDrawdown, s.Best, s.Worst)
	}
	if empty := trade.Summarize(nil); empty.Trades != 0 || empty.WinRate != 0 {
		t.Errorf("empty = %+v", empty)
	}
}
