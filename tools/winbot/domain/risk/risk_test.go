package risk_test

import (
	"errors"
	"math"
	"testing"

	"github.com/adirkuhn/b3core/tools/winbot/domain/market"
	"github.com/adirkuhn/b3core/tools/winbot/domain/risk"
	"github.com/adirkuhn/b3core/tools/winbot/domain/signal"
)

func limits() risk.Limits {
	return risk.Limits{
		RiskPerTrade:         risk.Reais(100),
		MaxDailyLoss:         risk.Reais(300),
		MaxContracts:         10,
		MaxTrades:            5,
		MaxConsecutiveLosses: 3,
		RewardRisk:           3,
		CostPerContractSide:  risk.Cents(25),
		ATRMultiplier:        1.5,
		MinStop:              50,
		MaxStop:              300,
	}
}

func TestMoneyFormat(t *testing.T) {
	tests := map[risk.Money]string{risk.Reais(1234) + 56: "R$ 1.234,56", -risk.Cents(5): "-R$ 0,05", 0: "R$ 0,00"}
	for m, want := range tests {
		if got := m.String(); got != want {
			t.Errorf("String(%d) = %q, want %q", m, got, want)
		}
	}
}

func TestParseMoney(t *testing.T) {
	tests := map[string]risk.Money{"100": risk.Reais(100), "250,50": risk.Reais(250) + 50, "1.000,5": risk.Reais(1000) + 50, "12.34": risk.Reais(12) + 34}
	for in, want := range tests {
		got, err := risk.ParseMoney(in)
		if err != nil || got != want {
			t.Errorf("ParseMoney(%q) = %v, %v; want %v", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "-5", "abc", "1,234"} {
		if _, err := risk.ParseMoney(bad); err == nil {
			t.Errorf("ParseMoney(%q) error = nil", bad)
		}
	}
}

func TestPlanLongSizesByRisk(t *testing.T) {
	plan, err := risk.Propose(limits(), risk.Day{}, signal.Long, 130000, 60)
	if err != nil {
		t.Fatalf("Propose() error = %v", err)
	}
	// Stop: 60 × 1.5 = 90 points. Risk of a contract: 90 × R$0,20 + 2 × R$0,25 = R$18,50.
	// R$100 / R$18,50 = 5 contracts.
	if plan.Stop != 129910 || plan.Contracts != 5 {
		t.Errorf("plan = %+v, want stop 129910 and 5 contracts", plan)
	}
	// Net reward must be 3 × the net risk: target points t with
	// t × 20 − 50 ≥ 3 × 1850 → t ≥ 280, already on a step.
	if plan.Target != 130280 {
		t.Errorf("target = %d, want 130280", plan.Target)
	}
	if plan.Risk != risk.Cents(1850)*5 || plan.Reward < 3*plan.Risk {
		t.Errorf("risk %v reward %v, want R$92,50 and at least 3×", plan.Risk, plan.Reward)
	}
}

func TestPlanShortMirrors(t *testing.T) {
	plan, err := risk.Propose(limits(), risk.Day{}, signal.Short, 130000, 60)
	if err != nil {
		t.Fatalf("Propose() error = %v", err)
	}
	if plan.Stop != 130090 || plan.Target != 129720 {
		t.Errorf("plan = %+v, want stop 130090 and target 129720", plan)
	}
}

func TestStopIsClamped(t *testing.T) {
	plan, err := risk.Propose(limits(), risk.Day{}, signal.Long, 130000, 10)
	if err != nil {
		t.Fatalf("Propose() error = %v", err)
	}
	if plan.Stop != 129950 {
		t.Errorf("stop = %d, want the minimum of 50 points", plan.Stop)
	}
	plan, _ = risk.Propose(limits(), risk.Day{}, signal.Long, 130000, 1000)
	if plan.Stop != 129700 {
		t.Errorf("stop = %d, want the maximum of 300 points", plan.Stop)
	}
}

func TestRemainingDailyLossShrinksSize(t *testing.T) {
	day := risk.Day{Realized: -risk.Reais(250)} // R$50 left
	plan, err := risk.Propose(limits(), day, signal.Long, 130000, 60)
	if err != nil {
		t.Fatalf("Propose() error = %v", err)
	}
	if plan.Contracts != 2 { // R$50 / R$18,50
		t.Errorf("contracts = %d, want 2", plan.Contracts)
	}
}

func TestRefusals(t *testing.T) {
	tests := []struct {
		name string
		edit func(*risk.Limits, *risk.Day) (market.Points, float64)
		want error
	}{
		{"halted", func(_ *risk.Limits, d *risk.Day) (market.Points, float64) { d.Halted = true; return 130000, 60 }, risk.ErrHalted},
		{"daily loss used", func(_ *risk.Limits, d *risk.Day) (market.Points, float64) {
			d.Realized = -risk.Reais(300)
			return 130000, 60
		}, risk.ErrDailyLoss},
		{"too little left", func(_ *risk.Limits, d *risk.Day) (market.Points, float64) {
			d.Realized = -risk.Reais(290)
			return 130000, 60
		}, risk.ErrTooSmall},
		{"trades", func(_ *risk.Limits, d *risk.Day) (market.Points, float64) { d.Trades = 5; return 130000, 60 }, risk.ErrMaxTrades},
		{"losses in a row", func(_ *risk.Limits, d *risk.Day) (market.Points, float64) { d.ConsecutiveLosses = 3; return 130000, 60 }, risk.ErrConsecutiveLosses},
		{"risk too small", func(l *risk.Limits, _ *risk.Day) (market.Points, float64) {
			l.RiskPerTrade = risk.Reais(5)
			return 130000, 60
		}, risk.ErrTooSmall},
		{"no ATR", func(_ *risk.Limits, _ *risk.Day) (market.Points, float64) { return 130000, math.NaN() }, risk.ErrNoVolatility},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l, d := limits(), risk.Day{}
			entry, atr := tt.edit(&l, &d)
			if _, err := risk.Propose(l, d, signal.Long, entry, atr); !errors.Is(err, tt.want) {
				t.Errorf("Propose() error = %v, want %v", err, tt.want)
			}
		})
	}
	if _, err := risk.Propose(limits(), risk.Day{}, signal.None, 130000, 60); err == nil {
		t.Error("Propose(None) error = nil")
	}
}

func TestValidateLimits(t *testing.T) {
	if err := limits().Validate(); err != nil {
		t.Fatalf("Validate() error = %v", err)
	}
	bad := []func(*risk.Limits){
		func(l *risk.Limits) { l.RiskPerTrade = 0 },
		func(l *risk.Limits) { l.MaxDailyLoss = 0 },
		func(l *risk.Limits) { l.MaxDailyLoss = risk.Reais(50) }, // less than one trade
		func(l *risk.Limits) { l.MaxContracts = 0 },
		func(l *risk.Limits) { l.RewardRisk = 0.5 },
		func(l *risk.Limits) { l.MinStop = 0 },
		func(l *risk.Limits) { l.MaxStop = 40 },
		func(l *risk.Limits) { l.ATRMultiplier = 0 },
		func(l *risk.Limits) { l.MaxTrades = 0 },
		func(l *risk.Limits) { l.CostPerContractSide = -1 },
	}
	for i, edit := range bad {
		l := limits()
		edit(&l)
		if err := l.Validate(); err == nil {
			t.Errorf("case %d: Validate() error = nil", i)
		}
	}
}

func TestDailyLossHit(t *testing.T) {
	l := limits()
	if risk.DailyLossHit(l, risk.Day{Realized: -risk.Reais(200)}, -risk.Reais(99)) {
		t.Error("hit at R$299 of loss")
	}
	if !risk.DailyLossHit(l, risk.Day{Realized: -risk.Reais(200)}, -risk.Reais(100)) {
		t.Error("not hit at R$300 of loss")
	}
}

func TestDayRecord(t *testing.T) {
	var d risk.Day
	d = d.Record(-risk.Reais(10))
	d = d.Record(-risk.Reais(10))
	if d.ConsecutiveLosses != 2 || d.Trades != 2 || d.Realized != -risk.Reais(20) {
		t.Errorf("day = %+v", d)
	}
	d = d.Record(risk.Reais(30))
	if d.ConsecutiveLosses != 0 || d.Realized != risk.Reais(10) {
		t.Errorf("day = %+v", d)
	}
}

func partialLimits() risk.Limits {
	l := limits()
	l.MinStop, l.MaxStop, l.MaxContracts, l.RewardRisk = 80, 80, 2, 2
	l.PartialR, l.PartialContracts = 1, 1
	return l
}

func TestAPartialClosesSomeContractsAtItsRewardAndTheRestGoesToTheTarget(t *testing.T) {
	p, err := risk.Propose(partialLimits(), risk.Day{}, signal.Long, 130000, 50)
	if err != nil {
		t.Fatal(err)
	}
	// 80 points cost R$ 16,50 a contract with costs; the partial nets that
	// once, the target twice; the stop of the rest moves to cover the costs.
	want := risk.Plan{Side: signal.Long, Entry: 130000, Stop: 129920, Target: 130170, Contracts: 2,
		Risk: 2 * 1650, Reward: 1650 + 3350, Partial: 130085, PartialContracts: 1, Breakeven: 130005}
	if p != want {
		t.Errorf("plan = %+v\nwant   %+v", p, want)
	}
	short, _ := risk.Propose(partialLimits(), risk.Day{}, signal.Short, 130000, 50)
	if short.Partial != 129915 || short.Breakeven != 129995 {
		t.Errorf("short = %+v", short)
	}
}

func TestOneContractTradesWithoutAPartial(t *testing.T) {
	l := partialLimits()
	l.RiskPerTrade = risk.Reais(20)
	p, err := risk.Propose(l, risk.Day{}, signal.Long, 130000, 50)
	if err != nil || p.Contracts != 1 || p.PartialContracts != 0 || p.Partial != 0 || p.Reward != 3350 {
		t.Errorf("plan = %+v, %v", p, err)
	}
}

func TestAPartialMustComeBeforeTheTargetAndLeaveAContract(t *testing.T) {
	for name, change := range map[string]func(*risk.Limits){
		"at the target":      func(l *risk.Limits) { l.PartialR = 2 },
		"negative":           func(l *risk.Limits) { l.PartialR = -1 },
		"every contract":     func(l *risk.Limits) { l.PartialContracts = 2 },
		"no contract":        func(l *risk.Limits) { l.PartialContracts = 0 },
		"negative contracts": func(l *risk.Limits) { l.PartialR, l.PartialContracts = 0, -1 },
	} {
		l := partialLimits()
		change(&l)
		if l.Validate() == nil {
			t.Errorf("%s: a partial %v of %d contracts at %v was taken", name, l.PartialR, l.PartialContracts, l.RewardRisk)
		}
	}
	if err := partialLimits().Validate(); err != nil {
		t.Error(err)
	}
}

func TestTheStopMovesToBreakevenAndTrailsAtItsReward(t *testing.T) {
	l := limits()
	l.BreakevenR, l.TrailR = 1.5, 2
	p, err := risk.Propose(l, risk.Day{}, signal.Long, 130000, 100)
	if err != nil || p.BreakevenR != 1.5 || p.TrailR != 2 || p.Breakeven != 130005 {
		t.Errorf("plan = %+v, %v", p, err)
	}
	if off, _ := risk.Propose(limits(), risk.Day{}, signal.Long, 130000, 100); off.Breakeven != 0 || off.BreakevenR != 0 || off.TrailR != 0 {
		t.Errorf("plan without them = %+v", off)
	}
	for name, change := range map[string]func(*risk.Limits){
		"breakeven at the target": func(l *risk.Limits) { l.BreakevenR = 3 },
		"trail at the target":     func(l *risk.Limits) { l.TrailR = 3 },
		"negative":                func(l *risk.Limits) { l.BreakevenR = -1 },
	} {
		l := limits()
		change(&l)
		if l.Validate() == nil {
			t.Errorf("%s was taken", name)
		}
	}
}

// The order strategy of a chart platform in points: 2 contracts, a stop of
// 80, the first out at 50 and the second at 200.
func TestTheTargetAndThePartialInPoints(t *testing.T) {
	l := limits()
	l.MinStop, l.MaxStop, l.MaxContracts = 80, 80, 2
	l.TargetPoints, l.PartialPoints, l.PartialContracts = 200, 50, 1
	p, err := risk.Propose(l, risk.Day{}, signal.Short, 130000, 50)
	if err != nil {
		t.Fatal(err)
	}
	if p.Stop != 130080 || p.Target != 129800 || p.Partial != 129950 || p.PartialContracts != 1 || p.Contracts != 2 || p.Breakeven != 129995 {
		t.Errorf("plan = %+v", p)
	}
	if want := risk.Money(50*20-50) + risk.Money(200*20-50); p.Reward != want {
		t.Errorf("reward = %d, want %d", p.Reward, want)
	}
	l.PartialPoints = 200
	if l.Validate() == nil {
		t.Error("a partial at the target was taken")
	}
	l.PartialPoints, l.TargetPoints = 50, 3
	if l.Validate() == nil {
		t.Error("a target under a tick was taken")
	}
}

// The target at the next level of the day in the way of the trade, and the
// stop a tick behind the first candle.
func TestTheTargetAtTheNextLevelAndTheStopBehindTheFirstCandle(t *testing.T) {
	l := limits()
	l.RewardRisk, l.TargetAtLevel = 2, true
	day := risk.Day{}
	// A stop of 60 needs a target of 130 for 2R with the costs.
	lv := risk.Levels{Prices: []market.Points{700, 1200, 1500}}
	p, err := risk.ProposeAt(l, day, signal.Long, 1000, 40, lv)
	if err != nil || p.Stop != 940 || p.Target != 1200 || p.Reward != (200*20-50)*risk.Money(p.Contracts) {
		t.Errorf("long to the next level = %+v, %v", p, err)
	}
	if p, err := risk.ProposeAt(l, day, signal.Short, 1000, 40, lv); err != nil || p.Target != 700 {
		t.Errorf("short to the next level = %+v, %v", p, err)
	}
	if _, err := risk.ProposeAt(l, day, signal.Long, 1000, 40, risk.Levels{Prices: []market.Points{1100, 1500}}); !errors.Is(err, risk.ErrTargetTooClose) {
		t.Errorf("a level too close = %v", err)
	}
	if p, err := risk.ProposeAt(l, day, signal.Long, 1000, 40, risk.Levels{Prices: []market.Points{900}}); err != nil || p.Target != 1130 {
		t.Errorf("no level in the way = %+v, %v", p, err)
	}

	l.TargetAtLevel, l.StopAtLevel = false, true
	p, err = risk.ProposeAt(l, day, signal.Long, 1000, 40, risk.Levels{StopLong: 930, StopShort: 1080})
	if err != nil || p.Stop != 925 {
		t.Errorf("long behind the first low = %+v, %v", p, err)
	}
	if p, _ := risk.ProposeAt(l, day, signal.Short, 1000, 40, risk.Levels{StopLong: 930, StopShort: 1080}); p.Stop != 1085 {
		t.Errorf("short behind the first high = %+v", p)
	}
	if p, _ := risk.ProposeAt(l, day, signal.Long, 1000, 40, risk.Levels{StopLong: 1010}); p.Stop != 940 {
		t.Errorf("a first low over the entry = %+v", p)
	}
	if p, _ := risk.ProposeAt(l, day, signal.Long, 1000, 40, risk.Levels{StopLong: 500}); p.Stop != 1000-l.MaxStop {
		t.Errorf("a first low too far = %+v", p)
	}
}

func TestNoTradeOpensOnceTheDayMadeItsTarget(t *testing.T) {
	l := limits()
	l.DailyTarget = risk.Reais(400)
	if _, err := risk.Propose(l, risk.Day{Realized: risk.Reais(399)}, signal.Long, 1000, 40); err != nil {
		t.Errorf("under the target: %v", err)
	}
	if _, err := risk.Propose(l, risk.Day{Realized: risk.Reais(400)}, signal.Long, 1000, 40); !errors.Is(err, risk.ErrDailyTarget) {
		t.Errorf("at the target: %v", err)
	}
	l.DailyTarget = 0
	if _, err := risk.Propose(l, risk.Day{Realized: risk.Reais(5000)}, signal.Long, 1000, 40); err != nil {
		t.Errorf("no target: %v", err)
	}
	l.DailyTarget = -1
	if l.Validate() == nil {
		t.Error("a target under zero was taken")
	}
}

func TestRoomToTheNextLevelKeepsTheTargetByItsReward(t *testing.T) {
	l := limits()
	l.RewardRisk, l.RoomToLevel = 2, true
	// A stop of 60 needs a target of 130 for 2R with the costs.
	if p, err := risk.ProposeAt(l, risk.Day{}, signal.Long, 1000, 40, risk.Levels{Prices: []market.Points{700, 1200}}); err != nil || p.Target != 1130 {
		t.Errorf("room to the level = %+v, %v", p, err)
	}
	if _, err := risk.ProposeAt(l, risk.Day{}, signal.Long, 1000, 40, risk.Levels{Prices: []market.Points{1100}}); !errors.Is(err, risk.ErrTargetTooClose) {
		t.Errorf("a resistance before the target = %v", err)
	}
	if _, err := risk.ProposeAt(l, risk.Day{}, signal.Short, 1000, 40, risk.Levels{Prices: []market.Points{920}}); !errors.Is(err, risk.ErrTargetTooClose) {
		t.Errorf("a support before the target = %v", err)
	}
}

func TestALadderAimsOneContractAtTheRewardAndOneAtEachOfTheNextTwoLevels(t *testing.T) {
	l := limits()
	l.RewardRisk, l.MaxContracts, l.Ladder = 2, 3, true
	l.RiskPerTrade, l.MaxDailyLoss = risk.Reais(300), risk.Reais(900)
	// A stop of 60 needs a target of 130 for 2R with the costs.
	lv := risk.Levels{Prices: []market.Points{900, 1100, 1300, 1500}}
	p, err := risk.ProposeAt(l, risk.Day{}, signal.Long, 1000, 40, lv)
	if err != nil || p.Contracts != 3 || p.Partial != 1130 || p.PartialContracts != 1 || p.Partial2 != 1300 || p.Partial2Contracts != 1 || p.Target != 1500 {
		t.Errorf("long ladder = %+v, %v", p, err)
	}
	if p, _ := risk.ProposeAt(l, risk.Day{}, signal.Short, 1000, 40, lv); p.Partial != 870 || p.Partial2 != 870-60 || p.Target != 870-120 {
		t.Errorf("short with no level beyond its reward: by its risk = %+v", p)
	}
	l.MaxContracts = 2
	if p, _ := risk.ProposeAt(l, risk.Day{}, signal.Long, 1000, 40, lv); p.Partial != 1130 || p.Partial2Contracts != 0 || p.Target != 1300 {
		t.Errorf("two contracts = %+v", p)
	}
	l.MaxContracts = 1
	if p, _ := risk.ProposeAt(l, risk.Day{}, signal.Long, 1000, 40, lv); p.PartialContracts != 0 || p.Target != 1130 {
		t.Errorf("one contract = %+v", p)
	}
	l.MaxContracts, l.PartialR, l.PartialContracts = 3, 1, 1
	if err := l.Validate(); err == nil {
		t.Error("a ladder with a partial was taken")
	}
}

func TestTheStopBehindALevelKeepsItsOffset(t *testing.T) {
	l := limits()
	l.StopAtLevel, l.StopOffset = true, 20
	if p, err := risk.ProposeAt(l, risk.Day{}, signal.Long, 1000, 40, risk.Levels{StopLong: 900}); err != nil || p.Stop != 875 {
		t.Errorf("long = %+v, %v", p, err)
	}
	if p, _ := risk.ProposeAt(l, risk.Day{}, signal.Short, 1000, 40, risk.Levels{StopShort: 1100}); p.Stop != 1125 {
		t.Errorf("short = %+v", p)
	}
	l.StopOffset = -1
	if l.Validate() == nil {
		t.Error("a negative offset was taken")
	}
}

func TestAPlanWithoutATargetHasNoTargetOrReward(t *testing.T) {
	l := limits()
	l.NoTarget = true
	p, err := risk.Propose(l, risk.Day{}, signal.Long, 130000, 100)
	if err != nil {
		t.Fatal(err)
	}
	if p.Target != 0 || p.Reward != 0 || p.TargetPoints() != 0 {
		t.Errorf("plan = %+v, want no target", p)
	}
	if s := p.Shift(10); s.Target != 0 || s.Entry != p.Entry+10 {
		t.Errorf("shifted = %+v, want no target", s)
	}
}

func TestATrailWithoutATargetNeedsNoReward(t *testing.T) {
	l := limits()
	l.NoTarget, l.TrailR, l.RewardRisk = true, 2, 1
	if err := l.Validate(); err != nil {
		t.Errorf("Validate() = %v, want a trail past the reward allowed without a target", err)
	}
	l.Ladder = true
	if err := l.Validate(); err == nil {
		t.Error("a ladder of targets without a target was allowed")
	}
}
