package application

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/adirkuhn/b3core/tools/winbot/domain/advice"
	"github.com/adirkuhn/b3core/tools/winbot/domain/indicator"
	"github.com/adirkuhn/b3core/tools/winbot/domain/market"
	"github.com/adirkuhn/b3core/tools/winbot/domain/risk"
	"github.com/adirkuhn/b3core/tools/winbot/domain/session"
	"github.com/adirkuhn/b3core/tools/winbot/domain/signal"
	"github.com/adirkuhn/b3core/tools/winbot/domain/trade"
)

// Config is how the engine trades.
type Config struct {
	// Mode names the run in the journal and the screen: simulation, live or
	// replay. The broker decides whether orders are real.
	Mode   string
	Symbol string
	// Unwatched is a run no screen reads, as a backtest: its state is kept
	// only by Finish, instead of on every step.
	Unwatched bool
	// Signs, when given, shares what the signs told with the other engines
	// of the same bars, as the tries of a backtest of a day.
	Signs    *signal.Signs
	Limits   risk.Limits
	Rules    signal.Rules
	Schedule session.Schedule
	// TriggerFrame is the frame whose close checks for an entry, and StopFrame
	// the frame whose ATR places the stop.
	TriggerFrame, StopFrame market.Timeframe
	// FirstCandle is the frame of the first candle of the session whose
	// high and low are levels of the day; 5 minutes when 0.
	FirstCandle market.Timeframe
	// StopBar, above 0, places the stop of a plan that stops at a level
	// behind a bar of StopFrame, under its low for a long and over its high
	// for a short, in place of the first candle: 1 is the last bar, 2 the
	// bar before it.
	StopBar int
	// StopMid places the stop of a plan that stops at a level a tick behind
	// the middle of the first candle, for a long and a short alike.
	StopMid bool
	// RangeMinutes, above 0, is the range the sign orb breaks: the high and
	// low of the minutes from RangeFrom after the open. StopRange places the
	// stop of a plan that stops at a level a tick behind it, and StopMid
	// behind its middle.
	RangeFrom    time.Duration
	RangeMinutes int
	StopRange    bool
	// EntryOnBreak waits, once the signs agree, for the price to pass the
	// last bar of TriggerFrame, over its high for a long and under its low
	// for a short, for a bar of TriggerFrame; and enters there, or not at
	// all.
	EntryOnBreak bool
	// Just tunes the sign just, and Velez the sign velez.
	Just  signal.JustRule
	Velez signal.VelezRule
	// MaxHold, above 0, closes a position held this long at the market.
	MaxHold time.Duration
	// TrailBars, above 0, moves the stop at each close of a bar of
	// TrailFrame behind the last TrailBars bars closed since the entry,
	// TrailOffset points past their lowest low for a long and their highest
	// high for a short.
	TrailBars   int
	TrailFrame  market.Timeframe
	TrailOffset market.Points
	// PyramidAdds, above 0, adds a contract to the position each time the
	// price goes PyramidStepR times the risk of the plan in favour past the
	// last fill, at most PyramidAdds times. The contracts added share the
	// stop, and no add is sent while all of them would lose more at the stop
	// than the risk of a trade or the loss left of the day.
	PyramidAdds  int
	PyramidStepR float64
	// RegimeMinRange, above 0, trades only on a day whose last RegimeDays
	// sessions moved on average at least this percent of their close, from
	// the hourly bars; with fewer sessions known it does not trade.
	RegimeDays     int
	RegimeMinRange float64
	// MinConfidence is the least confidence of the advisor, from 0 to 100.
	MinConfidence  int
	AdvisorTimeout time.Duration
	// AdvisorOptional trades on the signs alone when there is no advisor. It is
	// for replays; live trading always asks.
	AdvisorOptional bool
	// Cooldown is the wait after a trade closes before the next may open.
	Cooldown time.Duration
	// Stretch skips a move that has run before the advisor is asked.
	Stretch signal.Stretch
	// Side is the only way trades open, or both when None.
	Side signal.Direction
	// AdvisorCooldown is the wait after the advisor refuses a side before it
	// is asked of that side again: each answer is a paid call, and the same
	// picture a minute later gets the same answer. Zero asks every time.
	AdvisorCooldown time.Duration
	// HistoryBars is how many bars of each frame are read at the start.
	HistoryBars int
	// PollEvery is the wait between reads of the feed; zero for a replay.
	PollEvery time.Duration
}

// ErrPositionOpen refuses a change of the limits while a position is open.
var ErrPositionOpen = errors.New("a position is open: change the limits when flat")

// haltForeign halts the day when the broker holds a position the bot did not
// open, since its risk is unknown.
const haltForeign = "the broker holds a position of the symbol the bot did not open"

// haltDailyLoss is the reason of a halt by the daily loss, which Resume keeps.
const haltDailyLoss = "daily loss reached"

const (
	atrBars      = 14
	recentBars   = 20
	keptDecision = 30
	// feedRetry is the wait after the feed fails.
	feedRetry = 2 * time.Second
)

// State is what the screen shows. It is a copy: reading it never blocks the
// engine.
type State struct {
	Mode, Symbol, Advisor string
	Status                string
	Now                   time.Time
	Last                  market.Tick
	Position              *trade.Position
	OpenResult            risk.Money
	Day                   risk.Day
	Limits                risk.Limits
	Halted                bool
	HaltReason            string
	Assessment            signal.Assessment
	// Decisions are the latest checks, the newest first.
	Decisions   []Decision
	TodayTrades []trade.Trade
	Today, All  trade.Stats
	// Analysis splits every trade of the mode, to show what works.
	Analysis trade.Analysis
}

type command int

const (
	cmdHalt command = iota
	cmdResume
	cmdFlatten
)

type request struct {
	cmd    command
	reason string
}

// Engine runs the trading day.
type Engine struct {
	cfg     Config
	feed    Feed
	clock   Clock
	broker  Broker
	advisor Advisor
	journal Journal
	log     *slog.Logger

	mu         sync.Mutex
	aggs       map[market.Timeframe]*market.Aggregator
	series     map[market.Timeframe]*market.Series
	warmEnd    map[market.Timeframe]time.Time
	sessionDay string
	sessionM1  []market.Bar
	// reader keeps the reading of each frame until it may change.
	reader *signal.Reader
	// The high and low of the session before the day of prevKey, found
	// once a day.
	prevKey string
	// regimeKey is the day the regime was read, and regimeWhy its answer.
	regimeKey, regimeWhy string
	prevClose            market.Points
	// waiting is the entry waiting for the break of the bar of its signs.
	waiting           *breakEntry
	prevHigh, prevLow market.Points
	last              market.Tick
	pos               *trade.Position
	day               risk.Day
	dayKey            string
	haltReason        string
	lastExit          time.Time
	// refusedAt and refused are when the advisor last refused a side, and
	// which.
	refusedAt time.Time
	// partialTried is when the partial was last sent, to try again slowly.
	partialTried time.Time
	// stopTried is when a moved stop was last sent, and addTried an add.
	stopTried, addTried time.Time
	refused             signal.Direction
	trades              []trade.Trade
	assessment          signal.Assessment
	decisions           []Decision
	status              string

	requests chan request
	state    atomic.Pointer[State]
}

// NewEngine wires an engine. The advisor may be nil only when the config
// makes it optional; log may be nil.
func NewEngine(cfg Config, feed Feed, clock Clock, broker Broker, advisor Advisor, journal Journal, log *slog.Logger) *Engine {
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	e := &Engine{
		cfg: cfg, feed: feed, clock: clock, broker: broker, advisor: advisor, journal: journal, log: log,
		aggs: map[market.Timeframe]*market.Aggregator{}, series: map[market.Timeframe]*market.Series{},
		warmEnd: map[market.Timeframe]time.Time{}, requests: make(chan request, 8), status: "starting",
	}
	size := max(cfg.HistoryBars, 100)
	e.reader = signal.NewReader()
	if cfg.Signs != nil {
		e.reader = signal.NewSharedReader(cfg.Signs)
	}
	for _, f := range market.Frames {
		e.aggs[f] = market.NewAggregator(f)
		e.series[f] = market.NewSeries(f, size)
	}
	e.publish()
	return e
}

// Halt closes the position and stops new trades until Resume.
func (e *Engine) Halt(reason string) { e.send(request{cmd: cmdHalt, reason: reason}) }

// Resume lifts a halt by hand. A halt by the daily loss stays for the day.
func (e *Engine) Resume() { e.send(request{cmd: cmdResume}) }

// Flatten closes the position and keeps trading.
func (e *Engine) Flatten() { e.send(request{cmd: cmdFlatten}) }

func (e *Engine) send(r request) {
	select {
	case e.requests <- r:
	default:
		e.log.Warn("command dropped: the engine is busy")
	}
}

// SetLimits changes the risk limits while flat.
func (e *Engine) SetLimits(l risk.Limits) error {
	if err := l.Validate(); err != nil {
		return err
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.pos != nil {
		return ErrPositionOpen
	}
	e.cfg.Limits = l
	e.publishLocked()
	return nil
}

// Finish closes the open position at the last price, as a replay does when
// its data ends. Call it after Run returns.
func (e *Engine) Finish(ctx context.Context) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.closePosition(ctx, trade.ExitSession)
	e.snapshot()
}

// State is the latest copy of what the engine knows.
func (e *Engine) State() State { return *e.state.Load() }

// Run trades until the context ends or a replay runs out.
func (e *Engine) Run(ctx context.Context) error {
	if err := e.start(ctx); err != nil {
		return err
	}
	for {
		e.handleRequests(ctx)
		ticks, err := e.feed.Ticks(ctx, e.cfg.Symbol)
		switch {
		case errors.Is(err, io.EOF):
			e.mu.Lock()
			e.manage(ctx)
			e.status = "replay ended"
			e.publishLocked()
			e.mu.Unlock()
			return nil
		case ctx.Err() != nil:
			return nil
		case err != nil:
			e.setStatus(fmt.Sprintf("feed: %v", err))
			e.log.Error("feed", "err", err)
			if !sleep(ctx, feedRetry) {
				return nil
			}
			continue
		}
		e.step(ctx, ticks)
		if e.cfg.PollEvery > 0 && !sleep(ctx, e.cfg.PollEvery) {
			return nil
		}
	}
}

func sleep(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

func (e *Engine) start(ctx context.Context) error {
	if e.advisor == nil && !e.cfg.AdvisorOptional {
		e.log.Warn("no advisor: no trade will open")
	}
	trades, err := e.journal.Trades(ctx)
	if err != nil {
		return fmt.Errorf("read the journal: %w", err)
	}
	foreign, err := e.broker.Positions(ctx, e.cfg.Symbol)
	if err != nil {
		return fmt.Errorf("read the positions of the broker: %w", err)
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.trades = trades
	e.rebuildDay(e.clock.Now())
	if foreign > 0 && e.pos == nil {
		e.halt(haltForeign)
	}
	for _, f := range market.Frames {
		if f < market.M1 || !e.warmEnd[f].IsZero() {
			continue
		}
		bars, err := e.feed.History(ctx, e.cfg.Symbol, f, e.cfg.HistoryBars)
		if err != nil {
			return fmt.Errorf("read the history of %s: %w", f, err)
		}
		for _, b := range bars {
			e.addBar(b)
		}
		if len(bars) > 0 {
			e.warmEnd[f] = bars[len(bars)-1].End()
		}
	}
	e.status = "running"
	e.publishLocked()
	return nil
}

// rebuildDay sums the trades of the day of now, so that a restart keeps the
// loss of the day.
func (e *Engine) rebuildDay(now time.Time) {
	key := e.cfg.Schedule.Day(now)
	// A halt by hand or by a foreign position lasts the day; the daily loss is
	// summed again from the trades.
	keep := key == e.dayKey && e.day.Halted && e.haltReason != haltDailyLoss
	e.dayKey = key
	e.day = risk.Day{Halted: keep}
	if !keep {
		e.haltReason = ""
	}
	for _, t := range e.trades {
		if e.cfg.Schedule.Day(t.ClosedAt) == e.dayKey {
			e.day = e.day.Record(t.Net)
		}
	}
	if risk.DailyLossHit(e.cfg.Limits, e.day, 0) {
		e.halt(haltDailyLoss)
	}
}

func (e *Engine) handleRequests(ctx context.Context) {
	for {
		select {
		case r := <-e.requests:
			e.mu.Lock()
			switch r.cmd {
			case cmdHalt:
				e.closePosition(ctx, trade.ExitManual)
				e.halt(r.reason)
			case cmdResume:
				if e.haltReason != haltDailyLoss && !risk.DailyLossHit(e.cfg.Limits, e.day, 0) {
					e.day.Halted, e.haltReason = false, ""
				}
			case cmdFlatten:
				e.closePosition(ctx, trade.ExitManual)
			}
			e.publishLocked()
			e.mu.Unlock()
		default:
			return
		}
	}
}

func (e *Engine) halt(reason string) {
	e.day.Halted = true
	e.haltReason = reason
	e.log.Warn("halted", "reason", reason)
}

func (e *Engine) setStatus(s string) {
	e.mu.Lock()
	e.status = s
	e.publishLocked()
	e.mu.Unlock()
}

// step takes the new ticks, follows the position and checks for an entry.
func (e *Engine) step(ctx context.Context, ticks []market.Tick) {
	e.mu.Lock()
	defer e.mu.Unlock()
	now := e.clock.Now()
	if key := e.cfg.Schedule.Day(now); key != e.dayKey {
		e.rebuildDay(now)
	}
	e.status = "running"
	triggered := false
	// The frames still warm by their history are found once a step, not
	// once a tick.
	aggs := make([]*market.Aggregator, len(market.Frames))
	warm := make([]time.Time, len(market.Frames))
	for i, f := range market.Frames {
		aggs[i], warm[i] = e.aggs[f], e.warmEnd[f]
	}
	for _, t := range ticks {
		e.last = t
		for i, f := range market.Frames {
			if t.At.Before(warm[i]) {
				continue
			}
			for _, b := range aggs[i].Add(t) {
				e.addBar(b)
				triggered = triggered || f == e.cfg.TriggerFrame
			}
		}
		if e.pos != nil {
			e.checkExit(ctx, t)
		} else if e.waiting != nil {
			e.tryBreak(ctx, t)
		}
	}
	for _, f := range market.Frames {
		for _, b := range e.aggs[f].CloseUntil(now) {
			e.addBar(b)
			triggered = triggered || f == e.cfg.TriggerFrame
		}
	}
	e.manage(ctx)
	if triggered && e.pos == nil && e.last.Last > 0 {
		e.tryEntry(ctx, now)
	}
	e.publishLocked()
}

func (e *Engine) addBar(b market.Bar) {
	e.series[b.Frame].Append(b)
	if e.pos != nil && e.cfg.TrailBars > 0 && b.Frame == e.cfg.TrailFrame {
		trailed := e.pos.TrailBy(e.series[b.Frame].View(), e.cfg.TrailBars, e.cfg.TrailOffset)
		e.pos = &trailed
	}
	if b.Frame != market.M1 {
		return
	}
	day := e.cfg.Schedule.Day(b.Start)
	if day != e.sessionDay {
		e.sessionDay, e.sessionM1 = day, nil
	}
	if !b.Start.Before(e.cfg.Schedule.Start(b.Start)) {
		if n := len(e.sessionM1); n > 0 && e.sessionM1[n-1].Start.Equal(b.Start) {
			e.sessionM1[n-1] = b
		} else {
			e.sessionM1 = append(e.sessionM1, b)
		}
	}
}

func (e *Engine) checkExit(ctx context.Context, t market.Tick) {
	tracked := e.pos.Track(t)
	e.pos = &tracked
	if e.pos.PartialDue(t) {
		e.takePartial(ctx, t)
	}
	if stop := e.pos.Stop(); stop != e.pos.StopSent {
		e.moveStop(ctx, t, stop)
	}
	fill, reason, closed, err := e.broker.Exited(ctx, *e.pos, t)
	if err != nil {
		e.status = fmt.Sprintf("broker: %v", err)
		e.log.Error("check exit", "err", err)
		return
	}
	if closed {
		e.finish(fill, reason)
		return
	}
	e.tryAdd(ctx, t)
}

// tryAdd adds a contract to the position once the price went a step of the
// risk in favour, while the contracts with it would lose at the stop no more
// than the risk of a trade and the loss left of the day. A failure is tried
// again on a later tick, at most once a second.
func (e *Engine) tryAdd(ctx context.Context, t market.Tick) {
	if len(e.pos.Adds) >= e.cfg.PyramidAdds || !e.pos.AddDue(t, e.cfg.PyramidStepR) || t.At.Sub(e.addTried) < time.Second {
		return
	}
	e.addTried = t.At
	at := t.BuyPrice()
	if e.pos.Plan.Side == signal.Short {
		at = t.SellPrice()
	}
	limit := min(e.cfg.Limits.RiskPerTrade, e.cfg.Limits.MaxDailyLoss+e.day.Realized)
	if e.pos.LossAtStop(at, e.cfg.Limits.CostPerContractSide) > limit {
		return
	}
	fill, err := e.broker.Add(ctx, *e.pos, 1, e.pos.Stop(), t)
	if err != nil {
		e.status = fmt.Sprintf("add failed: %v", err)
		e.log.Error("add", "err", err)
		return
	}
	filled := fill.At
	if filled.IsZero() {
		filled = t.At
	}
	added := e.pos.Add(fill.Price, filled)
	e.pos = &added
	if fill.Note != "" {
		e.status = "add: " + fill.Note
		e.log.Warn("add", "note", fill.Note)
	}
	e.log.Info("added", "price", fill.Price, "contracts", added.Contracts(), "stop", added.Stop())
}

// takePartial closes the contracts of the partial and moves the stop of the
// rest to the breakeven. A failure is tried again on a later tick, at most
// once a second, while the stop and target stay in the broker.
func (e *Engine) takePartial(ctx context.Context, t market.Tick) {
	if t.At.Sub(e.partialTried) < time.Second {
		return
	}
	e.partialTried = t.At
	_, contracts, stop := e.pos.NextPartial()
	fill, err := e.broker.Reduce(ctx, *e.pos, contracts, stop, t)
	if err != nil {
		e.status = fmt.Sprintf("partial failed: %v", err)
		e.log.Error("partial", "err", err)
		return
	}
	at := fill.At
	if at.IsZero() {
		at = t.At
	}
	taken := e.pos.TakePartial(at, fill.Price, e.cfg.Limits.CostPerContractSide)
	if fill.Note == "" {
		taken.StopSent = stop
	}
	e.pos = &taken
	if fill.Note != "" {
		e.status = "partial: " + fill.Note
		e.log.Warn("partial", "note", fill.Note)
	}
	e.log.Info("partial", "contracts", taken.Taken, "exit", fill.Price, "net", taken.Banked.String(), "stop", taken.Stop())
}

// moveStop sends the stop that moved to the broker, at most once a second.
// Until it holds there, the stop of before does.
func (e *Engine) moveStop(ctx context.Context, t market.Tick, stop market.Points) {
	if t.At.Sub(e.stopTried) < time.Second {
		return
	}
	e.stopTried = t.At
	if err := e.broker.MoveStop(ctx, *e.pos, stop); err != nil {
		e.status = fmt.Sprintf("stop not moved: %v", err)
		e.log.Error("move stop", "err", err)
		return
	}
	e.pos.StopSent = stop
	e.log.Info("stop moved", "stop", stop)
}

// manage closes the position at the daily loss or the end of the session.
func (e *Engine) manage(ctx context.Context) {
	if e.pos == nil {
		return
	}
	if e.cfg.Mode == "live" {
		e.checkExit(ctx, e.last)
		if e.pos == nil {
			return
		}
	}
	open := e.pos.OpenResult(e.last, e.cfg.Limits.CostPerContractSide)
	switch {
	case risk.DailyLossHit(e.cfg.Limits, e.day, open):
		e.closePosition(ctx, trade.ExitDailyLoss)
		e.halt(haltDailyLoss)
	case e.cfg.Schedule.MustFlatten(e.clock.Now()):
		e.closePosition(ctx, trade.ExitSession)
	case e.cfg.MaxHold > 0 && !e.clock.Now().Before(e.pos.OpenedAt.Add(e.cfg.MaxHold)):
		e.closePosition(ctx, trade.ExitTime)
	}
}

func (e *Engine) closePosition(ctx context.Context, reason trade.ExitReason) {
	if e.pos == nil {
		return
	}
	fill, err := e.broker.Close(ctx, *e.pos, e.last)
	if err != nil {
		// The stop and target stay in the broker; the next step tries again.
		e.status = fmt.Sprintf("close failed: %v", err)
		e.log.Error("close", "err", err)
		return
	}
	e.finish(fill, reason)
}

func (e *Engine) finish(fill Fill, reason trade.ExitReason) {
	at := fill.At
	if at.IsZero() {
		at = e.clock.Now()
	}
	t := e.pos.Close(at, fill.Price, reason, e.cfg.Limits.CostPerContractSide)
	if err := e.journal.RecordTrade(context.WithoutCancel(context.Background()), t); err != nil {
		e.log.Error("journal trade", "err", err)
	}
	e.trades = append(e.trades, t)
	e.day = e.day.Record(t.Net)
	e.lastExit = at
	e.pos = nil
	e.log.Info("closed", "reason", reason, "exit", fill.Price, "net", t.Net.String())
	if risk.DailyLossHit(e.cfg.Limits, e.day, 0) {
		e.halt(haltDailyLoss)
	}
}

func (e *Engine) input() signal.Input {
	in := signal.Input{Bars: map[market.Timeframe][]market.Bar{}, Session: e.sessionM1}
	for f, s := range e.series {
		in.Bars[f] = s.View()
	}
	in.Levels = e.levels()
	in.Just, in.Velez = e.cfg.Just, e.cfg.Velez
	return in
}

// levels are the high and low of the session before, from the 5-minute
// bars, and of the first candle of today, once it closed and when the
// minute bars of the session start at its open.
func (e *Engine) levels() signal.Levels {
	var lv signal.Levels
	if e.prevKey != e.dayKey {
		high, low, ok := signal.PreviousDay(e.series[market.M5].View(), e.cfg.Schedule.Day, e.dayKey)
		e.prevHigh, e.prevLow = high, low
		e.prevClose, _ = signal.PreviousClose(e.series[market.M5].View(), e.cfg.Schedule.Day, e.dayKey)
		if ok {
			e.prevKey = e.dayKey
		}
	}
	lv.PrevHigh, lv.PrevLow, lv.PrevClose = e.prevHigh, e.prevLow, e.prevClose
	frame := e.cfg.FirstCandle
	if frame <= 0 {
		frame = market.M5
	}
	if s := e.sessionM1; len(s) > 0 && s[0].Start.Before(e.cfg.Schedule.Start(s[0].Start).Add(frame.Duration())) {
		lv.FirstHigh, lv.FirstLow, _ = signal.FirstCandle(s, frame)
	}
	if e.cfg.RangeMinutes > 0 {
		from := e.cfg.Schedule.Start(e.clock.Now()).Add(e.cfg.RangeFrom)
		lv.RangeOwn = true
		lv.RangeHigh, lv.RangeLow, _ = signal.RangeOf(e.sessionM1, from, from.Add(time.Duration(e.cfg.RangeMinutes)*time.Minute))
	}
	return lv
}

// regime tells why the market of the day is too calm to trade, or nothing
// when it moves enough or the regime is off. It is read once a day.
func (e *Engine) regime() string {
	if e.cfg.RegimeMinRange <= 0 {
		return ""
	}
	if e.regimeKey != e.dayKey {
		e.regimeKey = e.dayKey
		pct, ok := signal.RegimeRange(e.series[market.H1].View(), e.cfg.Schedule.Day, e.dayKey, e.cfg.RegimeDays)
		switch {
		case !ok:
			e.regimeWhy = fmt.Sprintf("regime: fewer than %d sessions known", e.cfg.RegimeDays)
		case pct < e.cfg.RegimeMinRange:
			e.regimeWhy = fmt.Sprintf("regime: mean range %.2f%% under %.2f%%", pct, e.cfg.RegimeMinRange)
		default:
			e.regimeWhy = ""
		}
	}
	return e.regimeWhy
}

// tryEntry runs the checks of an entry, the cheapest first, and records the
// decision.
func (e *Engine) tryEntry(ctx context.Context, now time.Time) {
	d := Decision{At: now, Symbol: e.cfg.Symbol, Mode: e.cfg.Mode}
	defer func() { e.record(ctx, d) }()

	if ok, why := e.cfg.Schedule.CanEnter(now); !ok {
		d.Outcome, d.Reason = OutcomeSkipped, why
		return
	}
	if e.day.Halted {
		d.Outcome, d.Reason = OutcomeSkipped, "halted: "+e.haltReason
		return
	}
	if why := e.regime(); why != "" {
		d.Outcome, d.Reason = OutcomeSkipped, why
		return
	}
	if !e.lastExit.IsZero() && now.Sub(e.lastExit) < e.cfg.Cooldown {
		d.Outcome, d.Reason = OutcomeSkipped, "cooldown after the last trade"
		return
	}
	if !e.last.Booked() {
		d.Outcome, d.Reason = OutcomeSkipped, "no book on both sides: an auction"
		return
	}
	in := e.input()
	a := e.reader.Assess(in, e.cfg.Rules)
	e.assessment = a
	d.Side, d.Score = a.Direction, a.Score
	if !a.Agree {
		d.Outcome, d.Reason, d.Against = OutcomeSkipped, "the signs do not all agree", a.Against()
		return
	}
	if e.cfg.Side != signal.None && a.Direction != e.cfg.Side {
		d.Outcome, d.Reason = OutcomeSkipped, "only "+e.cfg.Side.String()+" trades"
		return
	}
	if stretched, why := e.cfg.Stretch.Stretched(in, a.Direction); stretched {
		d.Outcome, d.Reason = OutcomeSkipped, why
		return
	}
	entry := e.last.BuyPrice()
	if a.Direction == signal.Short {
		entry = e.last.SellPrice()
	}
	if entry <= 0 {
		entry = e.last.Last
	}
	atr := indicator.ATR(in.Bars[e.cfg.StopFrame], atrBars)
	lv := risk.Levels{Prices: in.Levels.All(), StopLong: in.Levels.FirstLow, StopShort: in.Levels.FirstHigh}
	if bars := in.Bars[e.cfg.StopFrame]; e.cfg.StopBar > 0 && len(bars) >= e.cfg.StopBar {
		bar := bars[len(bars)-e.cfg.StopBar]
		lv.StopLong, lv.StopShort = bar.Low, bar.High
	}
	if e.cfg.StopRange && in.Levels.RangeLow > 0 {
		lv.StopLong, lv.StopShort = in.Levels.RangeLow, in.Levels.RangeHigh
	}
	mid := in.Levels.FirstMid()
	if in.Levels.RangeOwn {
		mid = in.Levels.RangeMid()
	}
	if e.cfg.StopMid && mid > 0 {
		lv.StopLong, lv.StopShort = mid, mid
	}
	plan, err := risk.ProposeAt(e.cfg.Limits, e.day, a.Direction, entry, atr, lv)
	if err != nil {
		d.Outcome, d.Reason = OutcomeRefused, err.Error()
		return
	}
	d.Plan = &plan

	if e.advisor != nil && a.Direction == e.refused && now.Sub(e.refusedAt) < e.cfg.AdvisorCooldown {
		d.Outcome, d.Reason = OutcomeSkipped, "the advisor refused "+a.Direction.String()+" a moment ago: waiting"
		return
	}
	if e.advisor == nil {
		if !e.cfg.AdvisorOptional {
			d.Outcome, d.Reason = OutcomeRefused, "no advisor configured"
			return
		}
	} else {
		adv, err := e.ask(ctx, a, plan, in, atr)
		if err != nil {
			d.Outcome, d.Reason, d.AdviceErr = OutcomeRefused, "the advisor did not answer: no trade", err.Error()
			return
		}
		d.Advice = &adv
		ok, why := advice.Concur(a.Direction, adv, e.cfg.MinConfidence)
		d.Reason = why
		if !ok {
			d.Outcome = OutcomeRefused
			e.refused, e.refusedAt = a.Direction, now
			return
		}
	}

	if e.cfg.EntryOnBreak {
		e.wait(&d, a, atr, lv)
		return
	}
	e.open(ctx, &d, a, plan, atr)
}

// breakEntry is an entry waiting for the price to pass the bar of its signs.
type breakEntry struct {
	at       market.Points
	until    time.Time
	plan     risk.Plan
	a        signal.Assessment
	atr      float64
	decision Decision
}

// wait keeps the entry agreed for the break of the last bar of the trigger
// frame, sized from the price of the break.
func (e *Engine) wait(d *Decision, a signal.Assessment, atr float64, lv risk.Levels) {
	bars := e.series[e.cfg.TriggerFrame].View()
	if len(bars) == 0 {
		d.Outcome, d.Reason = OutcomeSkipped, "no bar to break"
		return
	}
	bar := bars[len(bars)-1]
	at := bar.High + market.TickSize
	if a.Direction == signal.Short {
		at = bar.Low - market.TickSize
	}
	plan, err := risk.ProposeAt(e.cfg.Limits, e.day, a.Direction, at, atr, lv)
	if err != nil {
		d.Outcome, d.Reason = OutcomeRefused, err.Error()
		return
	}
	why := strings.TrimPrefix(d.Reason+"; ", "; ") + fmt.Sprintf("the break of %d", at)
	d.Plan = &plan
	d.Outcome, d.Reason = OutcomeSkipped, fmt.Sprintf("waiting for the break of %d", at)
	e.waiting = &breakEntry{at: at, until: d.At.Add(e.cfg.TriggerFrame.Duration()), plan: plan, a: a, atr: atr,
		decision: Decision{Symbol: d.Symbol, Mode: d.Mode, Side: d.Side, Score: d.Score, Advice: d.Advice, Reason: why}}
}

// tryBreak enters the entry waiting once a tick passes its bar, and drops it
// once a bar went by or the day stops entries.
func (e *Engine) tryBreak(ctx context.Context, t market.Tick) {
	w := e.waiting
	if ok, _ := e.cfg.Schedule.CanEnter(t.At); !ok || !t.At.Before(w.until) || e.day.Halted {
		e.waiting = nil
		return
	}
	passed := t.Booked() && t.BuyPrice() >= w.at
	if w.plan.Side == signal.Short {
		passed = t.Booked() && t.SellPrice() <= w.at
	}
	if !passed {
		return
	}
	e.waiting = nil
	d := w.decision
	d.At = t.At
	defer func() { e.record(ctx, d) }()
	e.open(ctx, &d, w.a, w.plan, w.atr)
}

// open sends the order of a plan and keeps the position opened.
func (e *Engine) open(ctx context.Context, d *Decision, a signal.Assessment, plan risk.Plan, atr float64) {
	now := d.At
	fill, err := e.broker.Open(ctx, e.cfg.Symbol, plan, e.last)
	if err != nil {
		d.Outcome, d.Reason = OutcomeError, fmt.Sprintf("order failed: %v", err)
		return
	}
	// The stop and target keep their distance from the price filled.
	plan = plan.Shift(fill.Price - plan.Entry)
	d.Plan = &plan
	at := fill.At
	if at.IsZero() {
		at = now
	}
	e.pos = &trade.Position{ID: fill.ID, Symbol: e.cfg.Symbol, Plan: plan, OpenedAt: at, Live: e.cfg.Mode == "live", StopSent: plan.Stop,
		Context: entryContext(a, plan, atr, d.Advice, d.Reason)}
	d.Outcome = OutcomeOpened
	e.log.Info("opened", "side", plan.Side, "entry", plan.Entry, "stop", plan.Stop, "target", plan.Target, "contracts", plan.Contracts)
}

// entryContext keeps the decision to enter with the trade, for the analysis
// of what went right and wrong.
func entryContext(a signal.Assessment, plan risk.Plan, atr float64, adv *advice.Advice, reason string) *trade.Context {
	var votes []signal.Vote
	for _, f := range a.Frames {
		votes = append(votes, f.Votes...)
	}
	why := fmt.Sprintf("%s: all %d signs agree (score %d), ATR %.0f, stop %d points, %d contracts", plan.Side, len(votes), a.Score, atr, plan.StopPoints(), plan.Contracts)
	if adv != nil {
		why += fmt.Sprintf("; %s %d%%: %s", adv.Model, adv.Confidence, reason)
	} else {
		why += "; no advisor"
	}
	return &trade.Context{Why: why, Votes: votes, Score: a.Score, ATR: market.Points(math.Round(atr)),
		StopPoints: plan.StopPoints(), Advice: adv}
}

func (e *Engine) ask(ctx context.Context, a signal.Assessment, plan risk.Plan, in signal.Input, atr float64) (advice.Advice, error) {
	req := AdviceRequest{
		Symbol: e.cfg.Symbol, At: e.clock.Now(), Side: a.Direction, Score: a.Score, Plan: plan,
		VWAP: indicator.VWAP(in.Session), ATR: atr, DayResult: e.day.Realized, TradesDone: e.day.Trades,
	}
	if math.IsNaN(req.VWAP) {
		req.VWAP = 0
	}
	for _, f := range a.Frames {
		bars := in.Bars[f.Frame]
		recent := append([]market.Bar(nil), bars[max(0, len(bars)-recentBars):]...)
		req.Frames = append(req.Frames, FrameSummary{Frame: f.Frame, Votes: f.Votes, Recent: recent})
	}
	timeout := e.cfg.AdvisorTimeout
	if timeout <= 0 {
		timeout = 20 * time.Second
	}
	actx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	adv, err := e.advisor.Advise(actx, req)
	if err != nil {
		return advice.Advice{}, err
	}
	adv.Model = e.advisor.Name()
	return adv, nil
}

func (e *Engine) record(ctx context.Context, d Decision) {
	if err := e.journal.RecordDecision(context.WithoutCancel(ctx), d); err != nil {
		e.log.Error("journal decision", "err", err)
	}
	e.decisions = append([]Decision{d}, e.decisions...)
	if len(e.decisions) > keptDecision {
		e.decisions = e.decisions[:keptDecision]
	}
}

func (e *Engine) publish() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.snapshot()
}

func (e *Engine) publishLocked() {
	if !e.cfg.Unwatched {
		e.snapshot()
	}
}

// snapshot keeps a copy of what the engine knows for the screen.
func (e *Engine) snapshot() {
	s := State{
		Mode: e.cfg.Mode, Symbol: e.cfg.Symbol, Status: e.status, Now: e.clock.Now(), Last: e.last,
		Day: e.day, Limits: e.cfg.Limits, Halted: e.day.Halted, HaltReason: e.haltReason,
		Assessment: e.assessment, Decisions: append([]Decision(nil), e.decisions...),
	}
	if e.advisor != nil {
		s.Advisor = e.advisor.Name()
	}
	if e.pos != nil {
		p := *e.pos
		s.Position = &p
		s.OpenResult = p.OpenResult(e.last, e.cfg.Limits.CostPerContractSide)
	}
	for _, t := range e.trades {
		if e.cfg.Schedule.Day(t.ClosedAt) == e.dayKey {
			s.TodayTrades = append(s.TodayTrades, t)
		}
	}
	s.Today, s.All = trade.Summarize(s.TodayTrades), trade.Summarize(e.trades)
	s.Analysis = trade.Analyze(e.trades, e.cfg.Schedule.Location())
	e.state.Store(&s)
}
