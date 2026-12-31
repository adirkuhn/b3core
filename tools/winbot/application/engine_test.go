package application_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/adirkuhn/b3core/tools/winbot/application"
	"github.com/adirkuhn/b3core/tools/winbot/domain/advice"
	"github.com/adirkuhn/b3core/tools/winbot/domain/market"
	"github.com/adirkuhn/b3core/tools/winbot/domain/risk"
	"github.com/adirkuhn/b3core/tools/winbot/domain/session"
	"github.com/adirkuhn/b3core/tools/winbot/domain/signal"
	"github.com/adirkuhn/b3core/tools/winbot/domain/trade"
)

type rig struct {
	engine  *application.Engine
	feed    *fakeFeed
	broker  *fakeBroker
	advisor *fakeAdvisor
	journal *fakeJournal
	clock   *fakeClock
}

func config(t *testing.T) application.Config {
	t.Helper()
	sched, err := session.New(brt, "09:00", "18:25", 15*time.Minute, 30*time.Minute, 10*time.Minute, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	return application.Config{
		Mode:   "simulation",
		Symbol: "WING27",
		Limits: risk.Limits{
			RiskPerTrade: risk.Reais(100), MaxDailyLoss: risk.Reais(300), MaxContracts: 10,
			MaxTrades: 5, MaxConsecutiveLosses: 3, RewardRisk: 3, CostPerContractSide: risk.Cents(25),
			ATRMultiplier: 1.5, MinStop: 50, MaxStop: 300,
		},
		Rules:          signal.DefaultRules(),
		Schedule:       sched,
		TriggerFrame:   market.M1,
		StopFrame:      market.M5,
		MinConfidence:  80,
		AdvisorTimeout: time.Second,
		Cooldown:       5 * time.Minute,
		HistoryBars:    150,
	}
}

// market builds a rig whose every frame moves dir, with twenty minutes of
// ticks in the first batch and the given batches after it.
func newRig(t *testing.T, cfg application.Config, dir market.Points, more ...[]market.Tick) *rig {
	t.Helper()
	clock := &fakeClock{now: start}
	history := map[market.Timeframe][]market.Bar{}
	for _, f := range []market.Timeframe{market.M1, market.M5, market.M15, market.M30, market.H1} {
		history[f] = trend(f, 150, 30*dir, start)
	}
	last := history[market.M1][149].Close
	feed := &fakeFeed{history: history, clock: clock, batches: append([][]market.Tick{path(last, dir, 20*60)}, more...)}
	r := &rig{feed: feed, broker: &fakeBroker{}, journal: &fakeJournal{}, clock: clock,
		advisor: &fakeAdvisor{advice: advice.Advice{Direction: signal.Direction(dir), Confidence: 85, Reasons: "trend"}}}
	r.engine = application.NewEngine(cfg, feed, clock, r.broker, r.advisor, r.journal, nil)
	return r
}

func (r *rig) run(t *testing.T) application.State {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := r.engine.Run(ctx); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	return r.engine.State()
}

// lastTick is the last tick of the first batch.
func lastTick(r *rig) market.Tick {
	ticks := path(r.feed.history[market.M1][149].Close, 1, 20*60)
	return ticks[len(ticks)-1]
}

func TestOpensWhenSignsAndAdvisorAgree(t *testing.T) {
	r := newRig(t, config(t), 1)
	st := r.run(t)
	if len(r.broker.opened) != 1 {
		t.Fatalf("opened %d trades, last decision %+v", len(r.broker.opened), r.journal.last())
	}
	plan := r.broker.opened[0]
	if plan.Side != signal.Long || plan.Contracts < 1 || plan.Target-plan.Entry < 3*(plan.Entry-plan.Stop) {
		t.Errorf("plan = %+v, want a long of at least 1 to 3", plan)
	}
	if st.Position == nil || st.Position.Plan.Entry != plan.Entry {
		t.Errorf("state position = %+v", st.Position)
	}
	if d := r.journal.last(); d.Outcome != application.OutcomeOpened || d.Advice == nil || d.Plan == nil {
		t.Errorf("decision = %+v", d)
	}
}

func TestOpensShort(t *testing.T) {
	r := newRig(t, config(t), -1)
	r.run(t)
	if len(r.broker.opened) != 1 || r.broker.opened[0].Side != signal.Short {
		t.Fatalf("opened = %+v, last decision %+v", r.broker.opened, r.journal.last())
	}
}

func TestAdvisorBelowConfidenceRefuses(t *testing.T) {
	r := newRig(t, config(t), 1)
	r.advisor.advice.Confidence = 79
	r.run(t)
	if len(r.broker.opened) != 0 {
		t.Fatal("opened a trade under 80%")
	}
	if d := r.journal.last(); d.Outcome != application.OutcomeRefused || d.Advice == nil {
		t.Errorf("decision = %+v", d)
	}
}

func TestAdvisorFailureRefuses(t *testing.T) {
	r := newRig(t, config(t), 1)
	r.advisor.err = errors.New("timeout")
	r.run(t)
	if len(r.broker.opened) != 0 {
		t.Fatal("opened a trade without advice")
	}
	if d := r.journal.last(); d.Outcome != application.OutcomeRefused || d.AdviceErr == "" {
		t.Errorf("decision = %+v", d)
	}
}

func TestAdvisorAgainstRefuses(t *testing.T) {
	r := newRig(t, config(t), 1)
	r.advisor.advice.Direction = signal.Short
	r.run(t)
	if len(r.broker.opened) != 0 {
		t.Fatal("opened against the advisor")
	}
}

func TestDisagreementSkipsWithoutAsking(t *testing.T) {
	r := newRig(t, config(t), 1)
	r.feed.history[market.H1] = trend(market.H1, 150, -30, start)
	r.run(t)
	if len(r.broker.opened) != 0 || r.advisor.calls != 0 {
		t.Fatalf("opened %d, asked %d times", len(r.broker.opened), r.advisor.calls)
	}
	if d := r.journal.last(); d.Outcome != application.OutcomeSkipped || len(d.Against) == 0 {
		t.Errorf("decision = %+v", d)
	}
}

func TestNoAdvisorIsRefusedUnlessOptional(t *testing.T) {
	cfg := config(t)
	r := newRig(t, cfg, 1)
	r.engine = application.NewEngine(cfg, r.feed, r.clock, r.broker, nil, r.journal, nil)
	r.run(t)
	if len(r.broker.opened) != 0 {
		t.Fatal("opened without an advisor")
	}

	cfg.AdvisorOptional = true
	r = newRig(t, cfg, 1)
	r.engine = application.NewEngine(cfg, r.feed, r.clock, r.broker, nil, r.journal, nil)
	r.run(t)
	if len(r.broker.opened) != 1 {
		t.Fatalf("optional advisor: opened %d, last %+v", len(r.broker.opened), r.journal.last())
	}
}

func TestTargetClosesTheTrade(t *testing.T) {
	r := newRig(t, config(t), 1, []market.Tick{})
	r.run(t) // opens
	r.feed.batches = [][]market.Tick{{market.Tick{At: lastTick(r).At.Add(time.Second), Last: 140000, Bid: 140000, Ask: 140005, Volume: 1}}}
	pos := r.engine.State().Position
	r.broker.exit = &application.Fill{Price: pos.Plan.Target, At: lastTick(r).At.Add(time.Second)}
	r.broker.why = trade.ExitTarget
	st := r.run(t)
	if st.Position != nil || len(r.journal.trades) != 1 {
		t.Fatalf("position %+v, trades %d", st.Position, len(r.journal.trades))
	}
	if tr := r.journal.trades[0]; tr.ExitReason != trade.ExitTarget || tr.Net <= 0 {
		t.Errorf("trade = %+v", tr)
	}
	if st.Day.Trades != 1 || st.Day.Realized <= 0 || st.All.Wins != 1 {
		t.Errorf("day = %+v, stats = %+v", st.Day, st.All)
	}
}

func TestDailyLossFlattensAndHalts(t *testing.T) {
	cfg := config(t)
	cfg.Limits.MaxDailyLoss = risk.Reais(100)
	r := newRig(t, cfg, 1)
	r.run(t)
	pos := r.engine.State().Position
	if pos == nil {
		t.Fatal("no position")
	}
	// The price gaps far through the stop, which has not filled yet.
	drop := pos.Plan.Stop - 200
	at := lastTick(r).At.Add(time.Second)
	r.feed.batches = [][]market.Tick{{{At: at, Last: drop, Bid: drop, Ask: drop + 5, Volume: 1}}}
	st := r.run(t)
	if st.Position != nil || !st.Halted || r.broker.closed != 1 {
		t.Fatalf("position %+v halted %v closed %d", st.Position, st.Halted, r.broker.closed)
	}
	if r.journal.trades[0].ExitReason != trade.ExitDailyLoss {
		t.Errorf("exit = %s", r.journal.trades[0].ExitReason)
	}
}

func TestRestartRebuildsTheDay(t *testing.T) {
	cfg := config(t)
	r := newRig(t, cfg, 1)
	at := start.Add(-time.Hour)
	for range 3 {
		r.journal.trades = append(r.journal.trades, trade.Trade{ClosedAt: at, Net: -risk.Reais(100)})
	}
	st := r.run(t)
	if !st.Halted || st.Day.Realized != -risk.Reais(300) || len(r.broker.opened) != 0 {
		t.Errorf("day = %+v halted %v opened %d", st.Day, st.Halted, len(r.broker.opened))
	}
	// Yesterday's losses do not count today.
	r = newRig(t, cfg, 1)
	r.journal.trades = []trade.Trade{{ClosedAt: start.AddDate(0, 0, -1), Net: -risk.Reais(300)}}
	if st := r.run(t); st.Halted || st.Day.Trades != 0 {
		t.Errorf("yesterday counted: %+v", st.Day)
	}
}

func TestHaltClosesThePosition(t *testing.T) {
	r := newRig(t, config(t), 1)
	r.run(t)
	r.feed.batches = [][]market.Tick{{}}
	r.engine.Halt("by hand")
	st := r.run(t)
	if st.Position != nil || !st.Halted || st.HaltReason != "by hand" || r.broker.closed != 1 {
		t.Fatalf("state = %+v closed %d", st, r.broker.closed)
	}
	r.engine.Resume()
	r.feed.batches = [][]market.Tick{{}}
	if st := r.run(t); st.Halted {
		t.Error("resume did not lift a halt by hand")
	}
}

func TestResumeKeepsTheDailyLossHalt(t *testing.T) {
	r := newRig(t, config(t), 1)
	for range 3 {
		r.journal.trades = append(r.journal.trades, trade.Trade{ClosedAt: start.Add(-time.Hour), Net: -risk.Reais(100)})
	}
	r.run(t)
	r.engine.Resume()
	r.feed.batches = [][]market.Tick{{}}
	if st := r.run(t); !st.Halted {
		t.Error("resume lifted the daily loss halt")
	}
}

func TestEndOfSessionFlattens(t *testing.T) {
	r := newRig(t, config(t), 1)
	r.run(t)
	late := time.Date(2026, 12, 29, 18, 16, 0, 0, brt)
	tk := lastTick(r)
	tk.At = late
	r.feed.batches = [][]market.Tick{{tk}}
	st := r.run(t)
	if st.Position != nil || r.journal.trades[0].ExitReason != trade.ExitSession {
		t.Fatalf("position %+v trades %+v", st.Position, r.journal.trades)
	}
}

func TestOutsideHoursSkips(t *testing.T) {
	cfg := config(t)
	var err error
	cfg.Schedule, err = session.New(brt, "09:00", "11:10", 15*time.Minute, 30*time.Minute, 5*time.Minute, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	r := newRig(t, cfg, 1)
	r.run(t)
	if len(r.broker.opened) != 0 || r.advisor.calls != 0 {
		t.Fatal("entered in the last half hour")
	}
}

func TestForeignBrokerPositionHalts(t *testing.T) {
	r := newRig(t, config(t), 1)
	r.broker.positions = 1
	st := r.run(t)
	if !st.Halted || len(r.broker.opened) != 0 {
		t.Errorf("state = %+v", st)
	}
}

func TestSetLimits(t *testing.T) {
	r := newRig(t, config(t), 1)
	limits := config(t).Limits
	limits.RiskPerTrade = risk.Reais(50)
	if err := r.engine.SetLimits(limits); err != nil {
		t.Fatalf("SetLimits() error = %v", err)
	}
	limits.RiskPerTrade = 0
	if err := r.engine.SetLimits(limits); err == nil {
		t.Error("SetLimits accepted bad limits")
	}
	r.run(t)
	if len(r.broker.opened) != 1 || r.broker.opened[0].Risk > risk.Reais(50) {
		t.Fatalf("opened = %+v", r.broker.opened)
	}
	limits.RiskPerTrade = risk.Reais(80)
	if err := r.engine.SetLimits(limits); !errors.Is(err, application.ErrPositionOpen) {
		t.Errorf("SetLimits() with a position error = %v", err)
	}
}

func TestFinishClosesAtTheEnd(t *testing.T) {
	r := newRig(t, config(t), 1)
	r.run(t)
	r.engine.Finish(context.Background())
	if st := r.engine.State(); st.Position != nil || len(r.journal.trades) != 1 || r.journal.trades[0].ExitReason != trade.ExitSession {
		t.Errorf("position %+v trades %+v", st.Position, r.journal.trades)
	}
}

// A closed trade keeps why it was entered and how far it moved while open.
func TestTradeKeepsItsContextAndExcursions(t *testing.T) {
	r := newRig(t, config(t), 1, []market.Tick{})
	r.run(t) // opens
	pos := r.engine.State().Position
	if pos == nil || pos.Context == nil {
		t.Fatalf("position %+v has no context", pos)
	}
	c := pos.Context
	if c.Advice == nil || len(c.Votes) == 0 || c.Score != 100 || c.StopPoints <= 0 || c.ATR <= 0 || c.Why == "" {
		t.Errorf("context = %+v", c)
	}
	at := lastTick(r).At
	up, down := pos.Plan.Entry+80, pos.Plan.Entry-30
	r.feed.batches = [][]market.Tick{{
		{At: at.Add(time.Second), Last: up, Bid: up, Ask: up + 5, Volume: 1},
		{At: at.Add(2 * time.Second), Last: down, Bid: down, Ask: down + 5, Volume: 1},
	}}
	r.broker.exit = &application.Fill{Price: down, At: at.Add(2 * time.Second)}
	r.broker.why = trade.ExitManual
	r.run(t)
	if len(r.journal.trades) != 1 {
		t.Fatalf("trades %d", len(r.journal.trades))
	}
	tr := r.journal.trades[0]
	if tr.MaxFavorable != 80 || tr.MaxAdverse != 30 || tr.Context == nil {
		t.Errorf("trade favorable %d adverse %d context %v", tr.MaxFavorable, tr.MaxAdverse, tr.Context)
	}
}

// minutes splits the ticks of the first batch into batches of a minute, so
// that every minute closes and checks for an entry.
func minutes(r *rig) {
	ticks := r.feed.batches[0]
	var batches [][]market.Tick
	for i := 0; i < len(ticks); i += 60 {
		batches = append(batches, ticks[i:min(i+60, len(ticks))])
	}
	r.feed.batches = append(batches, r.feed.batches[1:]...)
}

func TestTheAdvisorIsNotAskedAgainSoonAfterARefusal(t *testing.T) {
	cfg := config(t)
	r := newRig(t, cfg, 1)
	minutes(r)
	r.advisor.advice.Confidence = 36
	r.run(t)
	every := r.advisor.calls

	cfg.AdvisorCooldown = 5 * time.Minute
	r = newRig(t, cfg, 1)
	minutes(r)
	r.advisor.advice.Confidence = 36
	r.run(t)
	if r.advisor.calls == 0 || r.advisor.calls*3 > every {
		t.Fatalf("asked %d times with a pause, %d without", r.advisor.calls, every)
	}
	waited := false
	for _, d := range r.journal.decisions {
		waited = waited || d.Outcome == application.OutcomeSkipped && d.Reason == "the advisor refused long a moment ago: waiting"
	}
	if !waited {
		t.Errorf("no decision tells the wait: last %+v", r.journal.last())
	}
}

func TestAStretchedMoveIsSkippedWithoutAskingTheAdvisor(t *testing.T) {
	cfg := config(t)
	cfg.Stretch = signal.Stretch{RSILimit: 55}
	r := newRig(t, cfg, 1)
	r.run(t)
	if len(r.broker.opened) != 0 || r.advisor.calls != 0 {
		t.Fatalf("opened %d, asked %d", len(r.broker.opened), r.advisor.calls)
	}
	if d := r.journal.last(); d.Outcome != application.OutcomeSkipped || !strings.HasPrefix(d.Reason, "stretched: RSI") {
		t.Errorf("decision = %+v", d)
	}
}

func TestThePartialClosesAContractAndTheRestStopsAtBreakeven(t *testing.T) {
	cfg := config(t)
	cfg.Limits.MinStop, cfg.Limits.MaxStop, cfg.Limits.MaxContracts, cfg.Limits.RewardRisk = 80, 80, 2, 2
	cfg.Limits.PartialR, cfg.Limits.PartialContracts = 1, 1
	r := newRig(t, cfg, 1, []market.Tick{})
	r.run(t) // opens
	pos := r.engine.State().Position
	if pos == nil || pos.Plan.Contracts != 2 || pos.Plan.PartialContracts != 1 {
		t.Fatalf("position = %+v", pos)
	}
	at := lastTick(r).At
	partial := pos.Plan.Partial
	r.feed.batches = [][]market.Tick{{{At: at.Add(time.Second), Last: partial, Bid: partial, Ask: partial + 5, Volume: 1}}}
	st := r.run(t)
	if len(r.broker.reduced) != 1 || r.broker.reduced[0] != [2]market.Points{1, pos.Plan.Breakeven} {
		t.Fatalf("reduced = %v, want 1 contract and the stop at %d", r.broker.reduced, pos.Plan.Breakeven)
	}
	if st.Position == nil || st.Position.Contracts() != 1 || st.Position.Banked <= 0 {
		t.Fatalf("after the partial: %+v", st.Position)
	}
	even := pos.Plan.Breakeven
	r.feed.batches = [][]market.Tick{{{At: at.Add(2 * time.Second), Last: even, Bid: even, Ask: even + 5, Volume: 1}}}
	r.broker.exit = &application.Fill{Price: even, At: at.Add(2 * time.Second)}
	r.broker.why = trade.ExitStop
	st = r.run(t)
	if st.Position != nil || len(r.journal.trades) != 1 {
		t.Fatalf("position %+v, trades %d", st.Position, len(r.journal.trades))
	}
	if tr := r.journal.trades[0]; tr.ExitReason != trade.ExitBreakeven || tr.Net <= 0 || tr.Taken != 1 {
		t.Errorf("trade = %s %s, taken %d", tr.ExitReason, tr.Net, tr.Taken)
	}
	if len(r.broker.reduced) != 1 {
		t.Errorf("partial sent %d times", len(r.broker.reduced))
	}
}

func TestTheStopMovedIsSentToTheBroker(t *testing.T) {
	cfg := config(t)
	cfg.Limits.BreakevenR = 1.5
	r := newRig(t, cfg, 1, []market.Tick{})
	r.run(t) // opens
	pos := r.engine.State().Position
	if pos == nil || pos.StopSent != pos.Plan.Stop {
		t.Fatalf("position = %+v", pos)
	}
	at := lastTick(r).At
	far := pos.Plan.Entry + 2*pos.Plan.StopPoints()
	r.feed.batches = [][]market.Tick{{{At: at.Add(time.Second), Last: far, Bid: far, Ask: far + 5, Volume: 1}, {At: at.Add(2 * time.Second), Last: far, Bid: far, Ask: far + 5, Volume: 1}}}
	st := r.run(t)
	if len(r.broker.moved) != 1 || r.broker.moved[0] != pos.Plan.Breakeven || st.Position.StopSent != pos.Plan.Breakeven {
		t.Errorf("moved = %v, stop sent %d, want once to %d", r.broker.moved, st.Position.StopSent, pos.Plan.Breakeven)
	}
}

func TestOnlyTheSideChosenIsTraded(t *testing.T) {
	cfg := config(t)
	cfg.Side = signal.Short
	r := newRig(t, cfg, 1)
	r.run(t)
	if len(r.broker.opened) != 0 || r.advisor.calls != 0 {
		t.Fatalf("opened %d, asked %d", len(r.broker.opened), r.advisor.calls)
	}
	if d := r.journal.last(); d.Outcome != application.OutcomeSkipped || !strings.Contains(d.Reason, "only short") {
		t.Errorf("decision = %+v", d)
	}
	r = newRig(t, cfg, -1)
	r.run(t)
	if len(r.broker.opened) != 1 {
		t.Errorf("a short was not opened: %+v", r.journal.last())
	}
}

func TestAnEngineNoOneWatchesKeepsItsStateForTheEnd(t *testing.T) {
	cfg := config(t)
	cfg.Unwatched = true
	r := newRig(t, cfg, 1)
	r.run(t)
	if st := r.engine.State(); st.Position != nil || len(st.Decisions) != 0 {
		t.Errorf("state kept while unwatched: %+v", st.Position)
	}
	r.engine.Finish(context.Background())
	if st := r.engine.State(); len(st.Decisions) == 0 || st.All.Trades != 1 {
		t.Errorf("state at the end = %d decisions, %d trades", len(st.Decisions), st.All.Trades)
	}
}

// waiting is the first decision that waits for the break of its bar.
func waiting(r *rig) *application.Decision {
	for i := range r.journal.decisions {
		if d := r.journal.decisions[i]; strings.HasPrefix(d.Reason, "waiting for the break") {
			return &d
		}
	}
	return nil
}

func TestAnEntryOnTheBreakWaitsForThePriceToPassTheBarOfTheSign(t *testing.T) {
	cfg := config(t)
	cfg.EntryOnBreak = true
	r := newRig(t, cfg, 1)
	ticks := r.feed.batches[0]
	r.feed.batches = append(r.feed.batches, move(ticks[len(ticks)-1], 5, 120))
	r.run(t)
	w := waiting(r)
	if w == nil || w.Plan == nil {
		t.Fatalf("no wait, last decision %+v", r.journal.last())
	}
	if len(r.broker.opened) != 1 || r.broker.opened[0].Entry != w.Plan.Entry || r.broker.opened[0].Stop != w.Plan.Stop {
		t.Fatalf("opened %+v, waited %+v", r.broker.opened, w.Plan)
	}
}

func TestAnEntryOnTheBreakIsDroppedWhenThePriceTurns(t *testing.T) {
	cfg := config(t)
	cfg.EntryOnBreak = true
	r := newRig(t, cfg, 1)
	ticks := r.feed.batches[0]
	// The price turns under the bar of the sign and keeps falling.
	turn := ticks[len(ticks)-1]
	turn.Last -= 1000
	r.feed.batches = append(r.feed.batches, move(turn, -5, 30))
	r.run(t)
	if waiting(r) == nil {
		t.Fatalf("no wait, last decision %+v", r.journal.last())
	}
	if len(r.broker.opened) != 0 {
		t.Errorf("opened %+v with no break", r.broker.opened)
	}
}

// move is a tick a second after from, each step points from the one before.
func move(from market.Tick, step market.Points, seconds int) []market.Tick {
	out := make([]market.Tick, seconds)
	for i := range out {
		p := from.Last + step*market.Points(i+1)
		out[i] = market.Tick{At: from.At.Add(time.Duration(i+1) * time.Second), Last: p, Bid: p - 5, Ask: p, Volume: 1}
	}
	return out
}

// In an auction the book is one-sided, the last a price no one can trade at.
func TestNoEntryOpensWithoutABookOnBothSides(t *testing.T) {
	for _, onBreak := range []bool{false, true} {
		cfg := config(t)
		cfg.EntryOnBreak = onBreak
		r := newRig(t, cfg, 1)
		ticks := r.feed.batches[0]
		auction := make([]market.Tick, len(ticks))
		for i, tk := range ticks {
			tk.Bid = 0
			auction[i] = tk
		}
		r.feed.batches = [][]market.Tick{auction, move(func() market.Tick { tk := auction[len(auction)-1]; tk.Bid = 0; return tk }(), 5, 60)}
		for i := range r.feed.batches[1] {
			r.feed.batches[1][i].Bid = 0
		}
		r.run(t)
		if len(r.broker.opened) != 0 {
			t.Errorf("on break %v: opened %+v in an auction", onBreak, r.broker.opened)
		}
		if d := r.journal.last(); !strings.Contains(d.Reason, "no book") && !onBreak {
			t.Errorf("decision = %+v", d)
		}
	}
}

func TestATradeHeldLongerThanItsBarsCloses(t *testing.T) {
	cfg := config(t)
	cfg.MaxHold = 8 * time.Minute
	r := newRig(t, cfg, 1)
	r.run(t)
	pos := r.engine.State().Position
	if pos == nil {
		t.Fatalf("no trade, last decision %+v", r.journal.last())
	}
	tk := lastTick(r)
	tk.At = pos.OpenedAt.Add(7 * time.Minute)
	r.feed.batches = [][]market.Tick{{tk}}
	if st := r.run(t); st.Position == nil {
		t.Fatal("closed before its bars")
	}
	tk.At = pos.OpenedAt.Add(8 * time.Minute)
	r.feed.batches = [][]market.Tick{{tk}}
	st := r.run(t)
	if st.Position != nil || len(r.journal.trades) != 1 || r.journal.trades[0].ExitReason != trade.ExitTime {
		t.Fatalf("position %+v trades %+v", st.Position, r.journal.trades)
	}
}

func TestTheStopTrailsBehindTheBarsClosedSinceTheEntry(t *testing.T) {
	cfg := config(t)
	cfg.Limits.NoTarget = true
	cfg.TrailBars, cfg.TrailFrame, cfg.TrailOffset = 3, market.M1, 5
	r := newRig(t, cfg, 1)
	r.run(t)
	pos := r.engine.State().Position
	if pos == nil {
		t.Fatalf("no trade, last decision %+v", r.journal.last())
	}
	first := pos.Stop()
	tk := lastTick(r)
	more := path(tk.Last, 1, 6*60)
	for i := range more {
		more[i].At = tk.At.Add(time.Duration(i+1) * time.Second)
	}
	r.feed.batches = [][]market.Tick{more}
	st := r.run(t)
	if st.Position == nil {
		t.Fatalf("closed, trades %+v", r.journal.trades)
	}
	if st.Position.Stop() <= first || st.Position.Plan.Target != 0 {
		t.Errorf("stop %d (first %d) target %d, want the stop raised and no target", st.Position.Stop(), first, st.Position.Plan.Target)
	}
	if len(r.broker.moved) == 0 {
		t.Error("the trailed stop was not sent to the broker")
	}
}

func TestTheStopAtTheMiddleOfTheFirstCandle(t *testing.T) {
	cfg := config(t)
	cfg.Limits.StopAtLevel, cfg.Limits.MaxStop = true, 5000
	cfg.Limits.RiskPerTrade, cfg.Limits.MaxDailyLoss = risk.Reais(2000), risk.Reais(6000)
	cfg.StopMid = true
	r := newRig(t, cfg, 1)
	r.run(t)
	if len(r.broker.opened) != 1 {
		t.Fatalf("no trade, last decision %+v", r.journal.last())
	}
	plan := r.broker.opened[0]
	var high, low market.Points
	for _, b := range r.feed.history[market.M1] {
		open := cfg.Schedule.Start(b.Start)
		if !b.Start.Before(open) && b.Start.Before(open.Add(5*time.Minute)) {
			if low == 0 || b.Low < low {
				low = b.Low
			}
			high = max(high, b.High)
		}
	}
	mid := (signal.Levels{FirstHigh: high, FirstLow: low}).FirstMid()
	if plan.Stop != mid-market.TickSize {
		t.Errorf("stop = %d, want a tick under the middle %d of the first candle %d-%d", plan.Stop, mid, low, high)
	}
}

func TestTheRegimeKeepsTheBotOutOfACalmMarket(t *testing.T) {
	cfg := config(t)
	cfg.RegimeDays, cfg.RegimeMinRange = 3, 50
	r := newRig(t, cfg, 1)
	r.run(t)
	if len(r.broker.opened) != 0 {
		t.Fatalf("opened %d trades in a calm regime", len(r.broker.opened))
	}
	if d := r.journal.last(); d.Outcome != application.OutcomeSkipped || !strings.HasPrefix(d.Reason, "regime:") {
		t.Errorf("decision = %+v, want skipped by the regime", d)
	}
	cfg.RegimeMinRange = 0.01
	r = newRig(t, cfg, 1)
	r.run(t)
	if len(r.broker.opened) != 1 {
		t.Errorf("opened %d trades in a moving regime, last decision %+v", len(r.broker.opened), r.journal.last())
	}
	cfg.RegimeDays = 300
	r = newRig(t, cfg, 1)
	r.run(t)
	if len(r.broker.opened) != 0 {
		t.Error("traded without the sessions the regime needs")
	}
}

func TestTheStopBehindARangeOfTheMorning(t *testing.T) {
	cfg := config(t)
	cfg.Limits.StopAtLevel, cfg.Limits.MaxStop = true, 5000
	cfg.Limits.RiskPerTrade, cfg.Limits.MaxDailyLoss = risk.Reais(2000), risk.Reais(6000)
	cfg.RangeFrom, cfg.RangeMinutes, cfg.StopRange = time.Hour, 30, true
	r := newRig(t, cfg, 1)
	r.run(t)
	if len(r.broker.opened) != 1 {
		t.Fatalf("no trade, last decision %+v", r.journal.last())
	}
	var low market.Points
	for _, b := range r.feed.history[market.M1] {
		from := cfg.Schedule.Start(b.Start).Add(time.Hour)
		if !b.Start.Before(from) && b.Start.Before(from.Add(30*time.Minute)) && (low == 0 || b.Low < low) {
			low = b.Low
		}
	}
	if plan := r.broker.opened[0]; low == 0 || plan.Stop != low-market.TickSize {
		t.Errorf("stop = %d, want a tick under the low %d of 10:00 to 10:30", plan.Stop, low)
	}
}

// pyramid runs a rig into a trade, then the price up a point a tick for
// minutes, and returns the state.
func pyramid(t *testing.T, cfg application.Config) (*rig, application.State) {
	t.Helper()
	cfg.Limits.NoTarget = true
	r := newRig(t, cfg, 1)
	r.run(t)
	if r.engine.State().Position == nil {
		t.Fatalf("no trade, last decision %+v", r.journal.last())
	}
	tk := lastTick(r)
	more := path(tk.Last, 1, 20*60)
	for i := range more {
		more[i].At = tk.At.Add(time.Duration(i+1) * time.Second)
	}
	r.feed.batches = [][]market.Tick{more}
	return r, r.run(t)
}

func TestTheBotAddsAContractEachStepOfTheRiskInFavour(t *testing.T) {
	cfg := config(t)
	cfg.Limits.MaxContracts = 1
	cfg.Limits.RiskPerTrade, cfg.Limits.MaxDailyLoss = risk.Reais(2000), risk.Reais(6000)
	cfg.PyramidAdds, cfg.PyramidStepR = 2, 1
	r, st := pyramid(t, cfg)
	if st.Position == nil {
		t.Fatalf("closed, trades %+v", r.journal.trades)
	}
	if len(st.Position.Adds) != 2 || len(r.broker.added) != 2 {
		t.Fatalf("adds %v, sent %v; want 2", st.Position.Adds, r.broker.added)
	}
	plan := st.Position.Plan
	step := plan.StopPoints()
	if (st.Position.Adds[0].Price-plan.Entry)*market.Points(plan.Side) < step || (st.Position.Adds[1].Price-st.Position.Adds[0].Price)*market.Points(plan.Side) < step || st.Position.Adds[0].At.IsZero() {
		t.Errorf("adds %v from %d, want a step of %d points each", st.Position.Adds, plan.Entry, step)
	}
	if st.Position.Contracts() != 3 {
		t.Errorf("contracts = %d, want 3", st.Position.Contracts())
	}
}

func TestTheBotAddsNoContractRiskingMoreThanATrade(t *testing.T) {
	cfg := config(t)
	cfg.Limits.MaxContracts = 1
	cfg.PyramidAdds, cfg.PyramidStepR = 2, 1
	// R$100 a trade pays for one contract, not for three stops of it.
	r, st := pyramid(t, cfg)
	if st.Position == nil {
		t.Fatalf("closed, trades %+v", r.journal.trades)
	}
	if len(st.Position.Adds) != 0 || len(r.broker.added) != 0 {
		t.Errorf("adds %v risking more than the trade allows", st.Position.Adds)
	}
}
