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

func withPartial() trade.Position {
	return trade.Position{Plan: risk.Plan{Side: signal.Long, Entry: 130000, Stop: 129920, Target: 130170, Contracts: 2,
		Risk: 3300, Partial: 130085, PartialContracts: 1, Breakeven: 130005}, OpenedAt: t0}
}

func TestThePartialClosesSomeContractsAndMovesTheStopToBreakeven(t *testing.T) {
	cost := risk.Cents(25)
	p := withPartial()
	if p.PartialDue(q(130080, 130085)) {
		t.Error("partial due before its price")
	}
	if !p.PartialDue(q(130085, 130090)) {
		t.Fatal("partial not due at its price")
	}
	p = p.TakePartial(t0.Add(time.Minute), 130085, cost)
	if p.PartialDue(q(130100, 130105)) {
		t.Error("partial taken twice")
	}
	if p.Contracts() != 1 || p.Stop() != 130005 || p.Banked != 1650 {
		t.Errorf("after the partial: %d contracts, stop %d, banked %d", p.Contracts(), p.Stop(), p.Banked)
	}
	// Back to the entry with its costs: the rest closes at no loss.
	exit, reason, ok := p.SimulatedExit(q(130005, 130010), 0)
	if !ok || exit != 130005 {
		t.Fatalf("exit = %d %s %v", exit, reason, ok)
	}
	tr := p.Close(t0.Add(2*time.Minute), exit, reason, cost)
	if tr.ExitReason != trade.ExitBreakeven || tr.Net != 1650+50 || tr.Plan.Contracts != 2 {
		t.Errorf("trade = %s %d, %d contracts", tr.ExitReason, tr.Net, tr.Plan.Contracts)
	}
	if open := p.OpenResult(q(130170, 130175), cost); open != 1650+3350 {
		t.Errorf("open result at the target = %d", open)
	}
	if tr := p.Close(t0, 130170, trade.ExitTarget, cost); tr.Net != 1650+3350 || math.Abs(tr.R()-5000.0/3300) > 1e-9 {
		t.Errorf("at the target: %d, R %.2f", tr.Net, tr.R())
	}
}

func TestAStopBeforeThePartialLosesEveryContract(t *testing.T) {
	p := withPartial()
	exit, reason, ok := p.SimulatedExit(q(129920, 129925), 0)
	tr := p.Close(t0, exit, reason, risk.Cents(25))
	if !ok || tr.ExitReason != trade.ExitStop || tr.Net != -3300 {
		t.Errorf("trade = %s %d", tr.ExitReason, tr.Net)
	}
}

func moving() trade.Position {
	return trade.Position{Plan: risk.Plan{Side: signal.Long, Entry: 130000, Stop: 129900, Target: 130300, Contracts: 1,
		Risk: 2050, Breakeven: 130005, BreakevenR: 1.5, TrailR: 2}, OpenedAt: t0}
}

func TestTheStopMovesToBreakevenThenTrailsTheBestPrice(t *testing.T) {
	p := moving()
	for _, step := range []struct {
		bid, stop market.Points
	}{{130100, 129900}, {130150, 130005}, {130120, 130005}, {130200, 130100}, {130260, 130160}, {130200, 130160}} {
		p = p.Track(q(step.bid, step.bid+5))
		if p.Stop() != step.stop {
			t.Errorf("at %d the stop is %d, want %d", step.bid, p.Stop(), step.stop)
		}
	}
	exit, reason, ok := p.SimulatedExit(q(130160, 130165), 0)
	if tr := p.Close(t0, exit, reason, risk.Cents(25)); !ok || tr.ExitReason != trade.ExitTrail || tr.Net <= 0 {
		t.Errorf("trade = %s %d", tr.ExitReason, tr.Net)
	}
	// A short mirrors it.
	s := trade.Position{Plan: risk.Plan{Side: signal.Short, Entry: 130000, Stop: 130100, Target: 129700, Contracts: 1,
		Breakeven: 129995, BreakevenR: 1.5, TrailR: 2}}
	if s = s.Track(q(129845, 129850)); s.Stop() != 129995 {
		t.Errorf("short stop at 1.5R = %d", s.Stop())
	}
	if s = s.Track(q(129790, 129795)); s.Stop() != 129895 {
		t.Errorf("short stop trailed = %d", s.Stop())
	}
}

func TestBackToBreakevenEndsAtNoLoss(t *testing.T) {
	p := moving().Track(q(130150, 130155))
	exit, reason, ok := p.SimulatedExit(q(130005, 130010), 0)
	if tr := p.Close(t0, exit, reason, risk.Cents(25)); !ok || tr.ExitReason != trade.ExitBreakeven || tr.Net != 50 {
		t.Errorf("trade = %s %d", tr.ExitReason, tr.Net)
	}
}

// A short is stopped by the trade that crossed its stop, not later when the
// old book of the recording moves at last.
func TestAStopIsReachedByATradeOverAnOldBook(t *testing.T) {
	p := trade.Position{Plan: risk.Plan{Side: signal.Short, Entry: 1000, Stop: 1080, Target: 800, Contracts: 1}}
	exit, reason, ok := p.SimulatedExit(market.Tick{Last: 1150, Bid: 1030, Ask: 1035}, 5)
	if !ok || reason != trade.ExitStop || exit != 1155 {
		t.Errorf("exit = %d %s %v", exit, reason, ok)
	}
}

// ladder is a long of three contracts: one at 130200, one at 130300 and the
// last at 130450.
func ladder() trade.Position {
	return trade.Position{Plan: risk.Plan{Side: signal.Long, Entry: 130000, Stop: 129900, Target: 130450, Contracts: 3,
		Partial: 130200, PartialContracts: 1, Partial2: 130300, Partial2Contracts: 1, Breakeven: 130005}, OpenedAt: t0}
}

func TestTheSecondPartialClosesAContractAndMovesTheStopToTheFirst(t *testing.T) {
	cost := risk.Cents(25)
	p := ladder()
	p = p.TakePartial(t0.Add(time.Minute), 130200, cost)
	if p.Contracts() != 2 || p.Stop() != 130005 {
		t.Fatalf("after the first: %d contracts, stop %d", p.Contracts(), p.Stop())
	}
	if p.PartialDue(q(130295, 130300)) || !p.PartialDue(q(130300, 130305)) {
		t.Fatal("the second partial is not due at its price")
	}
	at, contracts, stop := p.NextPartial()
	if at != 130300 || contracts != 1 || stop != 130200 {
		t.Errorf("next partial = %d %d %d", at, contracts, stop)
	}
	p = p.TakePartial(t0.Add(2*time.Minute), 130300, cost)
	if p.PartialDue(q(130400, 130405)) {
		t.Error("a third partial")
	}
	first, second := risk.Result(signal.Long, 130000, 130200, 1, cost), risk.Result(signal.Long, 130000, 130300, 1, cost)
	if p.Contracts() != 1 || p.Stop() != 130200 || p.Banked != first+second {
		t.Errorf("after the second: %d contracts, stop %d, banked %d", p.Contracts(), p.Stop(), p.Banked)
	}
	tr := p.Close(t0.Add(3*time.Minute), 130200, trade.ExitStop, cost)
	if tr.Net != first+second+first || tr.ExitReason != trade.ExitBreakeven {
		t.Errorf("trade = %s %d", tr.ExitReason, tr.Net)
	}
}

func bars(start time.Time, lows, highs []market.Points) []market.Bar {
	out := make([]market.Bar, len(lows))
	for i := range lows {
		out[i] = market.Bar{Start: start.Add(time.Duration(i) * 5 * time.Minute), Frame: market.M5,
			Open: lows[i] + 10, High: highs[i], Low: lows[i], Close: highs[i] - 10}
	}
	return out
}

func TestTheStopTrailsUnderTheLowestLowOfTheLastBars(t *testing.T) {
	lows := []market.Points{129950, 129980, 130020, 130050}
	highs := []market.Points{130100, 130150, 130200, 130250}
	pos := long()
	pos.Plan.Target = 0

	if got := pos.TrailBy(bars(t0, lows[:2], highs[:2]), 3, 5); got.Stop() != 129900 {
		t.Errorf("before 3 bars the stop is %d, want the first 129900", got.Stop())
	}
	got := pos.TrailBy(bars(t0, lows[:3], highs[:3]), 3, 5)
	if got.Stop() != 129945 {
		t.Fatalf("after 3 bars the stop is %d, want the lowest low 129950 less 5", got.Stop())
	}
	got = got.TrailBy(bars(t0, lows, highs), 3, 5)
	if got.Stop() != 129975 {
		t.Errorf("a fourth bar moves the stop to %d, want 129980 less 5", got.Stop())
	}
	lower := bars(t0, []market.Points{129950, 129980, 130020, 129960}, highs)
	if again := got.TrailBy(lower, 3, 5); again.Stop() != 129975 {
		t.Errorf("a lower low moved the stop back to %d, want it kept at 129975", again.Stop())
	}
	if tr := got.Close(t0.Add(time.Hour), 129970, trade.ExitStop, 0); tr.ExitReason != trade.ExitTrail {
		t.Errorf("the exit at the trailed stop is %q, want %q", tr.ExitReason, trade.ExitTrail)
	}
}

func TestTheTrailReadsOnlyTheBarsAfterTheEntry(t *testing.T) {
	pos := long()
	before := bars(t0.Add(-15*time.Minute), []market.Points{130000, 130010, 130020}, []market.Points{130100, 130110, 130120})
	if got := pos.TrailBy(before, 3, 5); got.Stop() != 129900 {
		t.Errorf("bars from before the entry moved the stop to %d", got.Stop())
	}
	mixed := append(before, bars(t0, []market.Points{130030, 130040}, []market.Points{130130, 130140})...)
	if got := pos.TrailBy(mixed, 3, 5); got.Stop() != 129900 {
		t.Errorf("two bars after the entry moved the stop to %d, want 3 first", got.Stop())
	}
}

func TestTheStopOfAShortTrailsOverTheHighestHigh(t *testing.T) {
	pos := short()
	lows := []market.Points{129800, 129750, 129700}
	highs := []market.Points{130050, 130020, 129990}
	if got := pos.TrailBy(bars(t0, lows, highs), 3, 5); got.Stop() != 130055 {
		t.Errorf("stop = %d, want the highest high 130050 plus 5", got.Stop())
	}
	if got := pos.TrailBy(bars(t0, lows, []market.Points{130150, 130120, 130110}), 3, 5); got.Stop() != 130100 {
		t.Errorf("a trail behind the first stop moved it to %d, want 130100 kept", got.Stop())
	}
}

func TestAPositionWithoutATargetExitsOnlyAtItsStop(t *testing.T) {
	pos := long()
	pos.Plan.Target = 0
	if _, _, closed := pos.SimulatedExit(q(131000, 131005), 5); closed {
		t.Error("a position without a target closed far in its favour")
	}
	if _, reason, closed := pos.SimulatedExit(q(129900, 129905), 5); !closed || reason != trade.ExitStop {
		t.Errorf("stop: closed %v reason %q", closed, reason)
	}
	sh := short()
	sh.Plan.Target = 0
	if _, _, closed := sh.SimulatedExit(q(129000, 129005), 5); closed {
		t.Error("a short without a target closed far in its favour")
	}
}
