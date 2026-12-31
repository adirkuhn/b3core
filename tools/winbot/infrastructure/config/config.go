// Package config reads and writes winbot.yaml, the only settings of the bot.
// API keys are never in it: they live in the Windows Credential Manager.
package config

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/adirkuhn/b3core/tools/winbot/application"
	"github.com/adirkuhn/b3core/tools/winbot/domain/contract"
	"github.com/adirkuhn/b3core/tools/winbot/domain/market"
	"github.com/adirkuhn/b3core/tools/winbot/domain/risk"
	"github.com/adirkuhn/b3core/tools/winbot/domain/session"
	"github.com/adirkuhn/b3core/tools/winbot/domain/signal"
)

// The modes.
const (
	Simulation = "simulation"
	Live       = "live"
	Replay     = "replay"
)

// Settings is winbot.yaml.
type Settings struct {
	// Mode is simulation, live or replay. Simulation is the default.
	Mode string `yaml:"mode"`
	// Symbol is a contract such as WING27, or auto for the current one.
	Symbol   string `yaml:"symbol"`
	RollDays int    `yaml:"roll_days"`
	DataDir  string `yaml:"data_dir"`

	Risk     RiskSettings     `yaml:"risk"`
	Session  SessionSettings  `yaml:"session"`
	Signals  SignalSettings   `yaml:"signals"`
	Advisor  AdvisorSettings  `yaml:"advisor"`
	MT5      MT5Settings      `yaml:"mt5"`
	Simulate SimulateSettings `yaml:"simulation"`

	CooldownMinutes int `yaml:"cooldown_minutes"`

	// Strategies are named changes to these settings, each as key=value
	// pairs apart by spaces, such as "reward_risk=1,5 frames.1m=off"; Strategy
	// names the one that runs, or none when empty.
	Strategy   string            `yaml:"strategy"`
	Strategies map[string]string `yaml:"strategies,omitempty"`
}

// strategyName is a name of a strategy: letters, digits, dots, dashes.
var strategyName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,39}$`)

// Selected is the settings with the changes of the strategy chosen, without
// strategies of their own.
func (s Settings) Selected() (Settings, error) {
	if s.Strategy == "" {
		return s, nil
	}
	changes, ok := s.Strategies[s.Strategy]
	if !ok {
		return s, fmt.Errorf("strategy %q is not saved", s.Strategy)
	}
	base := s
	base.Strategy, base.Strategies = "", nil
	out, err := Apply(base, changes)
	if err != nil {
		return s, fmt.Errorf("strategy %s: %w", s.Strategy, err)
	}
	return out, nil
}

// Try is the settings of a backtest try: the strategy it names, or else the
// one selected, then its other changes over that strategy.
func Try(s Settings, changes string) (Settings, error) {
	var rest []string
	for _, pair := range strings.Fields(changes) {
		if name, ok := strings.CutPrefix(pair, "strategy="); ok {
			if err := s.With("strategy", name); err != nil {
				return s, fmt.Errorf("%q: %w", pair, err)
			}
			continue
		}
		rest = append(rest, pair)
	}
	s, err := s.Selected()
	if err != nil {
		return s, err
	}
	// The try runs these settings alone: the other strategies saved are not
	// its own.
	s.Strategy, s.Strategies = "", nil
	return Apply(s, strings.Join(rest, " "))
}

// Apply changes the settings by key=value pairs apart by spaces.
func Apply(s Settings, changes string) (Settings, error) {
	for _, pair := range strings.Fields(changes) {
		key, value, ok := strings.Cut(pair, "=")
		if !ok {
			return s, fmt.Errorf("%q: use key=value", pair)
		}
		if err := s.With(key, value); err != nil {
			return s, fmt.Errorf("%q: %w", pair, err)
		}
	}
	return s, nil
}

// RiskSettings writes amounts in reais, as "100" or "250,50".
type RiskSettings struct {
	RiskPerTrade string `yaml:"risk_per_trade"`
	MaxDailyLoss string `yaml:"max_daily_loss"`
	// DailyTarget stops the entries of the day once it made this much; 0
	// is off.
	DailyTarget          string  `yaml:"daily_target"`
	MaxContracts         int     `yaml:"max_contracts"`
	MaxTrades            int     `yaml:"max_trades"`
	MaxConsecutiveLosses int     `yaml:"max_consecutive_losses"`
	RewardRisk           float64 `yaml:"reward_risk"`
	CostPerContractSide  string  `yaml:"cost_per_contract_side"`
	ATRMultiplier        float64 `yaml:"atr_multiplier"`
	MinStopPoints        int64   `yaml:"min_stop_points"`
	MaxStopPoints        int64   `yaml:"max_stop_points"`
	// PartialContracts close at PartialR × the risk, and the stop of the rest
	// moves to the entry with its costs; a PartialR of 0 turns it off.
	PartialR         float64 `yaml:"partial_r"`
	PartialContracts int     `yaml:"partial_contracts"`
	// The stop moves to the entry with its costs at BreakevenR × the stop in
	// favour, and trails the best price a stop behind from TrailR; 0 is off.
	BreakevenR float64 `yaml:"breakeven_r"`
	TrailR     float64 `yaml:"trail_r"`
	// TargetPoints and PartialPoints place the target and the partial at
	// fixed points from the entry instead of by reward_risk and partial_r;
	// 0 is off.
	TargetPoints  int64 `yaml:"target_points"`
	PartialPoints int64 `yaml:"partial_points"`
	// TargetMode is r, the target by reward_risk, or level, the next level
	// of the day in the way of the trade when there is one. StopMode is atr,
	// or first_candle, a tick behind the first candle of the session.
	TargetMode string `yaml:"target_mode"`
	StopMode   string `yaml:"stop_mode"`
	// StopOffsetPoints is how many points further than a tick behind its
	// level or bar the stop is.
	StopOffsetPoints int `yaml:"stop_offset_points"`
	// MaxBars, above 0, closes a position at the market once it was held
	// this many bars of the trigger frame.
	MaxBars int `yaml:"max_bars"`
	// TrailBars, above 0, moves the stop at each close of a bar of
	// TrailFrame, the stop frame when empty, behind the last TrailBars bars
	// closed since the entry, TrailOffsetPoints past their lowest low for a
	// long and their highest high for a short.
	TrailBars         int    `yaml:"trail_bars"`
	TrailFrame        string `yaml:"trail_frame"`
	TrailOffsetPoints int    `yaml:"trail_offset_points"`
	// PyramidAdds, above 0, adds a contract each time the price goes
	// PyramidStepR times the risk in favour past the last fill, at most this
	// many times, under the stop of the position, while all of them lose at
	// the stop no more than the risk of a trade.
	PyramidAdds  int     `yaml:"pyramid_adds"`
	PyramidStepR float64 `yaml:"pyramid_step_r"`
	// RegimeMinRangePct, above 0, trades only on a day whose last
	// RegimeDays sessions moved on average at least this percent of their
	// close.
	RegimeDays        int     `yaml:"regime_days"`
	RegimeMinRangePct float64 `yaml:"regime_min_range_pct"`
}

// SessionSettings are on the clock of Brasília.
type SessionSettings struct {
	Open                      string   `yaml:"open"`
	Close                     string   `yaml:"close"`
	NoEntryFirstMinutes       int      `yaml:"no_entry_first_minutes"`
	NoEntryLastMinutes        int      `yaml:"no_entry_last_minutes"`
	FlattenBeforeCloseMinutes int      `yaml:"flatten_before_close_minutes"`
	Blackouts                 []string `yaml:"blackouts"`
	Holidays                  []string `yaml:"holidays"`
}

// SignalSettings name the signs each frame is read by.
type SignalSettings struct {
	TriggerFrame string `yaml:"trigger_frame"`
	StopFrame    string `yaml:"stop_frame"`
	// Side is the only way trades open: both, long or short.
	Side string `yaml:"side"`
	// FirstCandle is the frame of the first candle of the session, whose
	// high and low are levels of the day.
	FirstCandle string              `yaml:"first_candle"`
	Frames      map[string][]string `yaml:"frames"`
	// MaxVWAPATR is how many ATRs of the 5-minute bars the price may be from
	// the VWAP the way of a trade; 0 is off.
	MaxVWAPATR float64 `yaml:"max_vwap_atr"`
	// RSILimit is the highest RSI of the minute bars for a long, and 100 less
	// it the lowest for a short; 0 is off.
	RSILimit int `yaml:"rsi_limit"`
	// EdgeATR is how many ATRs of 5m a buy must be under the top, and a sell
	// over the bottom, of the last EdgeBars 5-minute bars or of the session
	// when EdgeBars is 0. An EdgeATR of 0 is off.
	EdgeATR  float64 `yaml:"edge_atr"`
	EdgeBars int     `yaml:"edge_bars"`
	// Entry is close, at the close of the trigger bar the signs agree on, or
	// break, once the price passes that bar during the next one.
	Entry string `yaml:"entry"`
	// JustPercent is the least change from the close of yesterday the sign
	// just buys under, or sells over; JustBars the bars whose bottom or top
	// it breaks; JustMode break, at the break, or confirm, once the bar
	// closes back past what it broke.
	JustPercent float64 `yaml:"just_percent"`
	JustBars    int     `yaml:"just_bars"`
	JustMode    string  `yaml:"just_mode"`
	// VelezPosition is the setups the sign velez reads: 1, out of a squeeze
	// of the SMA 20 and the SMA 200; 3, the turn of a hockey stick; or both.
	// VelezTight is the most ATRs the averages and the price are apart in a
	// squeeze, VelezWide the least the averages are apart in a hockey stick,
	// and VelezBars how many bars before the last a squeeze counts.
	VelezPosition string  `yaml:"velez_position"`
	VelezTight    float64 `yaml:"velez_tight"`
	VelezWide     float64 `yaml:"velez_wide"`
	VelezBars     int     `yaml:"velez_bars"`
	// OrbMinutes, above 0, is the range the sign orb breaks and stop_mode
	// range stops behind: the high and low of those minutes from OrbStart,
	// the open of the session when empty.
	OrbStart   string `yaml:"orb_start"`
	OrbMinutes int    `yaml:"orb_minutes"`
}

// AdvisorSettings choose the AI model.
type AdvisorSettings struct {
	// Provider is claude, gemini or none. None is refused in live mode.
	Provider       string `yaml:"provider"`
	Model          string `yaml:"model"`
	Effort         string `yaml:"effort"`
	MinConfidence  int    `yaml:"min_confidence"`
	TimeoutSeconds int    `yaml:"timeout_seconds"`
	// CooldownMinutes is the wait after the advisor refuses a side before it
	// is asked of that side again. Zero asks every time.
	CooldownMinutes int `yaml:"cooldown_minutes"`
}

// MT5Settings run the bridge.
type MT5Settings struct {
	Python string `yaml:"python"`
	// Terminal is the terminal64.exe to open, when MetaTrader 5 does not find
	// the one running by itself.
	Terminal            string `yaml:"terminal"`
	Bridge              string `yaml:"bridge"`
	ServerOffsetMinutes int    `yaml:"server_offset_minutes"`
	PollMillis          int    `yaml:"poll_millis"`
	BacklogMinutes      int    `yaml:"backlog_minutes"`
	DeviationPoints     int    `yaml:"deviation_points"`
}

// SimulateSettings tune the simulated fills.
type SimulateSettings struct {
	SlippagePoints int64 `yaml:"slippage_points"`
}

// Default is a cautious start: simulation, R$100 a trade, R$300 a day.
func Default() Settings {
	context := []string{"trend", "momentum", "structure"}
	entry := []string{"trend", "momentum", "vwap"}
	return Settings{
		Mode: Simulation, Symbol: "auto", RollDays: 3, DataDir: "data",
		Risk: RiskSettings{
			RiskPerTrade: "100", MaxDailyLoss: "300", MaxContracts: 5, MaxTrades: 6, MaxConsecutiveLosses: 3,
			RewardRisk: 3, CostPerContractSide: "0,25", ATRMultiplier: 1.5, MinStopPoints: 50, MaxStopPoints: 300,
			PartialContracts: 1, TrailOffsetPoints: 5, RegimeDays: 10, PyramidStepR: 1,
		},
		Session: SessionSettings{
			Open: "09:00", Close: "18:25", NoEntryFirstMinutes: 15, NoEntryLastMinutes: 30, FlattenBeforeCloseMinutes: 10,
			Blackouts: []string{}, Holidays: []string{},
		},
		Signals: SignalSettings{TriggerFrame: "1m", StopFrame: "5m", Frames: map[string][]string{
			"60m": context, "30m": context, "15m": context,
			"5m": entry, "1m": append(append([]string(nil), entry...), "volume"), "30s": entry, "5s": entry,
		}, MaxVWAPATR: 1, RSILimit: 70, Side: "both", FirstCandle: "5m",
			Entry: "close", JustPercent: 1, JustBars: 12, JustMode: "break",
			VelezPosition: "1", VelezTight: 1, VelezWide: 3, VelezBars: 6},
		Advisor:  AdvisorSettings{Provider: "claude", Effort: "medium", MinConfidence: 80, TimeoutSeconds: 30, CooldownMinutes: 5},
		MT5:      MT5Settings{Python: `.venv\Scripts\python.exe`, Bridge: "bridge/mt5bridge.py", ServerOffsetMinutes: -180, PollMillis: 250, BacklogMinutes: 30, DeviationPoints: 10},
		Simulate: SimulateSettings{SlippagePoints: 5},

		CooldownMinutes: 5,
	}
}

// Load reads a settings file. Unknown keys are refused, so a typo cannot
// leave a limit at its default.
func Load(path string) (Settings, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return Settings{}, err
	}
	s := Default()
	// The frames of the file replace the defaults, not merge into them: a
	// frame left out is off.
	s.Signals.Frames = nil
	dec := yaml.NewDecoder(bytes.NewReader(raw))
	dec.KnownFields(true)
	if err := dec.Decode(&s); err != nil {
		return Settings{}, fmt.Errorf("%s: %w", path, err)
	}
	if s.Signals.Frames == nil {
		s.Signals.Frames = Default().Signals.Frames
	}
	if _, err := s.limits(); err != nil {
		return Settings{}, fmt.Errorf("%s: %w", path, err)
	}
	if err := s.Validate(); err != nil {
		return Settings{}, fmt.Errorf("%s: %w", path, err)
	}
	return s, nil
}

// Save writes the settings, replacing the file at once.
func Save(path string, s Settings) error {
	if err := s.Validate(); err != nil {
		return err
	}
	raw, err := yaml.Marshal(s)
	if err != nil {
		return err
	}
	header := []byte("# winbot settings, written by the app: change them in its Settings tab. Amounts in reais. API keys are kept in the Windows Credential Manager, never here.\n")
	tmp, err := os.CreateTemp(filepath.Dir(path), ".winbot-*.yaml")
	if err != nil {
		return err
	}
	_, werr := tmp.Write(append(header, raw...))
	cerr := tmp.Close()
	if err := errors.Join(werr, cerr); err != nil {
		_ = os.Remove(tmp.Name())
		return err
	}
	if err := os.Chmod(tmp.Name(), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// Validate checks every setting.
func (s Settings) Validate() error {
	switch s.Mode {
	case Simulation, Live, Replay:
	default:
		return fmt.Errorf("mode %q: use simulation, live or replay", s.Mode)
	}
	switch s.Advisor.Provider {
	case "claude", "gemini":
	case "none":
		if s.Mode == Live {
			return errors.New("live mode needs an advisor: claude or gemini")
		}
	default:
		return fmt.Errorf("advisor %q: use claude, gemini or none", s.Advisor.Provider)
	}
	if s.Advisor.Provider == "gemini" && s.Advisor.Model == "" {
		return errors.New("name the gemini model in advisor.model")
	}
	if s.Advisor.MinConfidence < 50 || s.Advisor.MinConfidence > 100 {
		return errors.New("advisor.min_confidence must be from 50 to 100")
	}
	if s.Advisor.TimeoutSeconds < 1 || s.Advisor.TimeoutSeconds > 120 {
		return errors.New("advisor.timeout_seconds must be from 1 to 120")
	}
	if s.Advisor.CooldownMinutes < 0 || s.Advisor.CooldownMinutes > 120 {
		return errors.New("advisor.cooldown_minutes must be from 0 to 120")
	}
	if s.Signals.MaxVWAPATR < 0 || s.Signals.MaxVWAPATR > 10 {
		return errors.New("signals.max_vwap_atr must be from 0 (off) to 10")
	}
	switch s.Signals.Side {
	case "both", "long", "short":
	default:
		return fmt.Errorf("signals.side %q: use both, long or short", s.Signals.Side)
	}
	switch s.Signals.Entry {
	case "close", "break":
	default:
		return fmt.Errorf("signals.entry %q: use close or break", s.Signals.Entry)
	}
	switch s.Signals.JustMode {
	case "break", "confirm":
	default:
		return fmt.Errorf("signals.just_mode %q: use break or confirm", s.Signals.JustMode)
	}
	if s.Signals.JustPercent < 0 || s.Signals.JustPercent > 20 || s.Signals.JustBars < 1 || s.Signals.JustBars > 200 {
		return errors.New("signals.just_percent must be from 0 to 20 and signals.just_bars from 1 to 200")
	}
	switch s.Signals.VelezPosition {
	case "1", "3", "both":
	default:
		return fmt.Errorf("signals.velez_position %q: use 1, 3 or both", s.Signals.VelezPosition)
	}
	if s.Signals.VelezTight <= 0 || s.Signals.VelezTight > 10 || s.Signals.VelezWide <= 0 || s.Signals.VelezWide > 20 ||
		s.Signals.VelezBars < 1 || s.Signals.VelezBars > 100 {
		return errors.New("signals.velez_tight must be over 0 and up to 10, signals.velez_wide over 0 and up to 20, and signals.velez_bars from 1 to 100")
	}
	if s.Risk.MaxBars < 0 || s.Risk.MaxBars > 500 {
		return errors.New("risk.max_bars must be from 0 to 500")
	}
	if s.Risk.TrailBars < 0 || s.Risk.TrailBars > 100 || s.Risk.TrailOffsetPoints < 0 || s.Risk.TrailOffsetPoints > 1000 {
		return errors.New("risk.trail_bars must be from 0 to 100 and risk.trail_offset_points from 0 to 1000")
	}
	if s.Risk.PyramidAdds < 0 || s.Risk.PyramidAdds > 5 || s.Risk.PyramidStepR < 0.25 || s.Risk.PyramidStepR > 5 {
		return errors.New("risk.pyramid_adds must be from 0 to 5 and risk.pyramid_step_r from 0.25 to 5")
	}
	if s.Risk.RegimeDays < 1 || s.Risk.RegimeDays > 30 || s.Risk.RegimeMinRangePct < 0 || s.Risk.RegimeMinRangePct > 10 {
		return errors.New("risk.regime_days must be from 1 to 30 and risk.regime_min_range_pct from 0 to 10")
	}
	if _, err := s.rangeFrom(); err != nil {
		return err
	}
	if _, err := s.trailFrame(); err != nil {
		return err
	}
	if s.Signals.EdgeATR < 0 || s.Signals.EdgeATR > 10 || s.Signals.EdgeBars < 0 || s.Signals.EdgeBars > 200 {
		return errors.New("signals.edge_atr must be from 0 to 10 and signals.edge_bars from 0 to 200")
	}
	if s.Signals.RSILimit != 0 && (s.Signals.RSILimit < 50 || s.Signals.RSILimit > 100) {
		return errors.New("signals.rsi_limit must be 0 (off) or from 50 to 100")
	}
	if s.Symbol != "auto" && !validSymbol(s.Symbol) {
		return fmt.Errorf("symbol %q: use auto or a contract such as WING27", s.Symbol)
	}
	if s.RollDays < 0 || s.RollDays > 10 {
		return errors.New("roll_days must be from 0 to 10")
	}
	if s.CooldownMinutes < 0 {
		return errors.New("cooldown_minutes cannot be negative")
	}
	if s.MT5.PollMillis < 100 || s.MT5.BacklogMinutes < 0 || s.MT5.DeviationPoints < 0 {
		return errors.New("mt5: poll_millis at least 100, backlog and deviation not negative")
	}
	if s.Simulate.SlippagePoints < 0 {
		return errors.New("simulation.slippage_points cannot be negative")
	}
	if _, err := s.limits(); err != nil {
		return err
	}
	if _, err := s.schedule(); err != nil {
		return err
	}
	if _, _, _, err := s.rules(); err != nil {
		return err
	}
	for name, changes := range s.Strategies {
		if !strategyName.MatchString(name) {
			return fmt.Errorf("strategy name %q: use letters, digits, dots and dashes", name)
		}
		base := s
		base.Strategy, base.Strategies = "", nil
		if _, err := Apply(base, changes); err != nil {
			return fmt.Errorf("strategy %s: %w", name, err)
		}
	}
	if _, ok := s.Strategies[s.Strategy]; s.Strategy != "" && !ok {
		return fmt.Errorf("strategy %q is not saved", s.Strategy)
	}
	return nil
}

func validSymbol(s string) bool {
	if len(s) != 6 || s[:3] != contract.Root {
		return false
	}
	return s[4] >= '0' && s[4] <= '9' && s[5] >= '0' && s[5] <= '9' && s[3] >= 'A' && s[3] <= 'Z'
}

// Limits turns the risk settings into limits.
func (s Settings) Limits() (risk.Limits, error) {
	e, err := s.Selected()
	if err != nil {
		return risk.Limits{}, err
	}
	return e.limits()
}

func (s Settings) limits() (risk.Limits, error) {
	parse := func(name, v string) (risk.Money, error) {
		m, err := risk.ParseMoney(v)
		if err != nil {
			return 0, fmt.Errorf("risk.%s: %w", name, err)
		}
		return m, nil
	}
	var l risk.Limits
	var err error
	if l.RiskPerTrade, err = parse("risk_per_trade", s.Risk.RiskPerTrade); err != nil {
		return l, err
	}
	if l.MaxDailyLoss, err = parse("max_daily_loss", s.Risk.MaxDailyLoss); err != nil {
		return l, err
	}
	if l.DailyTarget, err = parse("daily_target", cmp.Or(s.Risk.DailyTarget, "0")); err != nil {
		return l, err
	}
	if l.CostPerContractSide, err = parse("cost_per_contract_side", s.Risk.CostPerContractSide); err != nil {
		return l, err
	}
	l.MaxContracts, l.MaxTrades, l.MaxConsecutiveLosses = s.Risk.MaxContracts, s.Risk.MaxTrades, s.Risk.MaxConsecutiveLosses
	l.RewardRisk, l.ATRMultiplier = s.Risk.RewardRisk, s.Risk.ATRMultiplier
	l.MinStop, l.MaxStop = market.Points(s.Risk.MinStopPoints), market.Points(s.Risk.MaxStopPoints)
	l.PartialR, l.PartialContracts = s.Risk.PartialR, s.Risk.PartialContracts
	l.BreakevenR, l.TrailR = s.Risk.BreakevenR, s.Risk.TrailR
	l.TargetPoints, l.PartialPoints = market.Points(s.Risk.TargetPoints), market.Points(s.Risk.PartialPoints)
	l.StopOffset = market.Points(s.Risk.StopOffsetPoints)
	switch s.Risk.TargetMode {
	case "", "r":
	case "level":
		l.TargetAtLevel = true
	case "room":
		l.RoomToLevel = true
	case "ladder":
		l.Ladder = true
	case "none":
		l.NoTarget = true
	default:
		return l, fmt.Errorf("risk.target_mode %q: use r, level, room, ladder or none", s.Risk.TargetMode)
	}
	switch s.Risk.StopMode {
	case "", "atr":
	case "first_candle", "bar", "prev_bar", "range_mid":
		l.StopAtLevel = true
	case "range":
		if s.Signals.OrbMinutes == 0 {
			return l, errors.New("risk.stop_mode range needs signals.orb_minutes")
		}
		l.StopAtLevel = true
	default:
		return l, fmt.Errorf("risk.stop_mode %q: use atr, first_candle, bar, prev_bar, range or range_mid", s.Risk.StopMode)
	}
	return l, l.Validate()
}

// Brasilia is the clock of B3. Brazil keeps no summer time since 2019.
var Brasilia = time.FixedZone("BRT", -3*3600)

// Schedule turns the session settings into a schedule.
func (s Settings) Schedule() (session.Schedule, error) {
	e, err := s.Selected()
	if err != nil {
		return session.Schedule{}, err
	}
	return e.schedule()
}

func (s Settings) schedule() (session.Schedule, error) {
	x := s.Session
	if x.NoEntryFirstMinutes < 0 || x.NoEntryLastMinutes < 0 || x.FlattenBeforeCloseMinutes < 0 {
		return session.Schedule{}, errors.New("session minutes cannot be negative")
	}
	if x.FlattenBeforeCloseMinutes > x.NoEntryLastMinutes {
		return session.Schedule{}, errors.New("session: entries must stop before the positions are flattened")
	}
	return session.New(Brasilia, x.Open, x.Close, minutes(x.NoEntryFirstMinutes), minutes(x.NoEntryLastMinutes), minutes(x.FlattenBeforeCloseMinutes), x.Blackouts, x.Holidays)
}

func minutes(n int) time.Duration { return time.Duration(n) * time.Minute }

// Rules turns the signal settings into rules and frames.
func (s Settings) Rules() (signal.Rules, market.Timeframe, market.Timeframe, error) {
	e, err := s.Selected()
	if err != nil {
		return signal.Rules{}, 0, 0, err
	}
	return e.rules()
}

func (s Settings) rules() (signal.Rules, market.Timeframe, market.Timeframe, error) {
	rules := signal.Rules{Frames: map[market.Timeframe][]signal.Check{}}
	known := map[signal.Check]bool{signal.Trend: true, signal.Momentum: true, signal.VWAP: true, signal.Structure: true, signal.Volume: true, signal.Pullback: true,
		signal.Cross: true, signal.Larry91: true, signal.OpeningRange: true, signal.Bollinger: true, signal.Donchian: true,
		signal.RSI2: true, signal.VWAPTouch: true, signal.RSIBreak: true,
		signal.LevelBreak: true, signal.LevelReject: true, signal.UpBar: true, signal.UpBarClose: true, signal.Just: true, signal.LevelBar: true, signal.Velez: true}
	for name, checks := range s.Signals.Frames {
		frame, err := market.ParseTimeframe(name)
		if err != nil {
			return rules, 0, 0, fmt.Errorf("signals.frames: %w", err)
		}
		if len(checks) == 0 {
			return rules, 0, 0, fmt.Errorf("signals.frames.%s: name at least one sign", name)
		}
		for _, c := range checks {
			if !known[signal.Check(c)] {
				return rules, 0, 0, fmt.Errorf("signals.frames.%s: unknown sign %q", name, c)
			}
			rules.Frames[frame] = append(rules.Frames[frame], signal.Check(c))
		}
	}
	if len(rules.Frames) == 0 {
		return rules, 0, 0, errors.New("signals.frames: name at least one frame")
	}
	trigger, err := market.ParseTimeframe(s.Signals.TriggerFrame)
	if err != nil {
		return rules, 0, 0, fmt.Errorf("signals.trigger_frame: %w", err)
	}
	if trigger > market.M5 {
		return rules, 0, 0, errors.New("signals.trigger_frame: trades are on 5m or less")
	}
	stop, err := market.ParseTimeframe(s.Signals.StopFrame)
	if err != nil {
		return rules, 0, 0, fmt.Errorf("signals.stop_frame: %w", err)
	}
	if _, err := s.firstCandle(); err != nil {
		return rules, 0, 0, err
	}
	return rules, trigger, stop, nil
}

func (s Settings) firstCandle() (market.Timeframe, error) {
	if s.Signals.FirstCandle == "" {
		return market.M5, nil
	}
	f, err := market.ParseTimeframe(s.Signals.FirstCandle)
	if err != nil || f < market.M1 {
		return 0, fmt.Errorf("signals.first_candle %q: use 1m, 5m, 15m, 30m or 60m", s.Signals.FirstCandle)
	}
	return f, nil
}

// SymbolOn is the contract to trade on a day.
func (s Settings) SymbolOn(t time.Time) string {
	if s.Symbol == "auto" {
		return contract.Current(t.In(Brasilia), s.RollDays)
	}
	return s.Symbol
}

// Engine builds the config of the engine.
func (s Settings) Engine(now time.Time) (application.Config, error) {
	if err := s.Validate(); err != nil {
		return application.Config{}, err
	}
	s, err := s.Selected()
	if err != nil {
		return application.Config{}, err
	}
	limits, _ := s.limits()
	sched, _ := s.schedule()
	rules, trigger, stop, _ := s.rules()
	first, _ := s.firstCandle()
	trail, _ := s.trailFrame()
	rangeFrom, _ := s.rangeFrom()
	cfg := application.Config{
		Mode: s.Mode, Symbol: s.SymbolOn(now), Limits: limits, Rules: rules, Schedule: sched,
		TriggerFrame: trigger, StopFrame: stop, FirstCandle: first, StopBar: map[string]int{"bar": 1, "prev_bar": 2}[s.Risk.StopMode],
		StopMid:   s.Risk.StopMode == "range_mid",
		StopRange: s.Risk.StopMode == "range",
		RangeFrom: rangeFrom, RangeMinutes: s.Signals.OrbMinutes,
		MinConfidence:   s.Advisor.MinConfidence,
		AdvisorTimeout:  time.Duration(s.Advisor.TimeoutSeconds) * time.Second,
		AdvisorOptional: s.Advisor.Provider == "none" && s.Mode != Live,
		Cooldown:        minutes(s.CooldownMinutes), HistoryBars: 300,
		AdvisorCooldown: minutes(s.Advisor.CooldownMinutes),
		Stretch: signal.Stretch{MaxVWAPATR: s.Signals.MaxVWAPATR, RSILimit: float64(s.Signals.RSILimit),
			EdgeATR: s.Signals.EdgeATR, EdgeBars: s.Signals.EdgeBars},
		EntryOnBreak: s.Signals.Entry == "break",
		Just:         signal.JustRule{Percent: s.Signals.JustPercent, Bars: s.Signals.JustBars, Confirm: s.Signals.JustMode == "confirm"},
		Velez: signal.VelezRule{Position: map[string]int{"1": 1, "3": 3}[s.Signals.VelezPosition],
			Tight: s.Signals.VelezTight, Wide: s.Signals.VelezWide, Bars: s.Signals.VelezBars},
		MaxHold:    time.Duration(s.Risk.MaxBars) * time.Duration(trigger),
		RegimeDays: s.Risk.RegimeDays, RegimeMinRange: s.Risk.RegimeMinRangePct,
		TrailBars: s.Risk.TrailBars, TrailFrame: trail, TrailOffset: market.Points(s.Risk.TrailOffsetPoints),
		PyramidAdds: s.Risk.PyramidAdds, PyramidStepR: s.Risk.PyramidStepR,
		Side:      map[string]signal.Direction{"long": signal.Long, "short": signal.Short}[s.Signals.Side],
		PollEvery: time.Duration(s.MT5.PollMillis) * time.Millisecond,
	}
	if s.Mode == Replay {
		cfg.PollEvery = 0
	}
	return cfg, nil
}

// rangeFrom is how long after the open the range of orb_minutes starts.
func (s Settings) rangeFrom() (time.Duration, error) {
	n := s.Signals.OrbMinutes
	if n != 0 && (n < 5 || n > 180 || n%5 != 0) {
		return 0, errors.New("signals.orb_minutes must be 0 or from 5 to 180, in fives")
	}
	if s.Signals.OrbStart == "" {
		return 0, nil
	}
	if n == 0 {
		return 0, errors.New("signals.orb_start needs signals.orb_minutes")
	}
	start, err := time.Parse("15:04", s.Signals.OrbStart)
	if err != nil {
		return 0, fmt.Errorf("signals.orb_start %q: use HH:MM", s.Signals.OrbStart)
	}
	open, err1 := time.Parse("15:04", s.Session.Open)
	close, err2 := time.Parse("15:04", s.Session.Close)
	if err1 != nil || err2 != nil {
		return 0, errors.New("signals.orb_start: the session hours are invalid")
	}
	from := start.Sub(open)
	if from < 0 || start.Add(time.Duration(n)*time.Minute).After(close) {
		return 0, fmt.Errorf("signals.orb_start %s: the range must fall inside the session", s.Signals.OrbStart)
	}
	return from, nil
}

// trailFrame is the frame whose bars move the stop of trail_bars: the stop
// frame when none is named.
func (s Settings) trailFrame() (market.Timeframe, error) {
	name := s.Risk.TrailFrame
	if name == "" {
		name = s.Signals.StopFrame
	}
	f, err := market.ParseTimeframe(name)
	if err != nil {
		return 0, fmt.Errorf("risk.trail_frame: %w", err)
	}
	return f, nil
}

// With changes one setting of those a backtest tries, by its name in
// winbot.yaml, and checks the settings. The frames are copied, so that the
// settings it came from keep theirs.
func (s *Settings) With(key, value string) error {
	number := func() (float64, error) { return strconv.ParseFloat(strings.ReplaceAll(value, ",", "."), 64) }
	whole := func() (int, error) { return strconv.Atoi(value) }
	next := *s
	var err error
	switch key {
	case "reward_risk":
		next.Risk.RewardRisk, err = number()
	case "atr_multiplier":
		next.Risk.ATRMultiplier, err = number()
	case "max_stop_points":
		var n int
		n, err = whole()
		next.Risk.MaxStopPoints = int64(n)
	case "min_stop_points":
		var n int
		n, err = whole()
		next.Risk.MinStopPoints = int64(n)
	case "strategy":
		next.Strategy = value
		if value == "none" {
			next.Strategy = ""
		}
	case "blackouts":
		next.Session.Blackouts = []string{}
		if value != "none" {
			next.Session.Blackouts = strings.Split(value, "+")
		}
	case "no_entry_first_minutes":
		next.Session.NoEntryFirstMinutes, err = whole()
	case "no_entry_last_minutes":
		next.Session.NoEntryLastMinutes, err = whole()
	case "max_contracts":
		next.Risk.MaxContracts, err = whole()
	case "risk_per_trade":
		_, err = risk.ParseMoney(value)
		next.Risk.RiskPerTrade = value
	case "max_daily_loss":
		_, err = risk.ParseMoney(value)
		next.Risk.MaxDailyLoss = value
	case "daily_target":
		_, err = risk.ParseMoney(value)
		next.Risk.DailyTarget = value
	case "max_trades":
		next.Risk.MaxTrades, err = whole()
	case "max_consecutive_losses":
		next.Risk.MaxConsecutiveLosses, err = whole()
	case "target_points":
		var n int
		n, err = whole()
		next.Risk.TargetPoints = int64(n)
	case "partial_points":
		var n int
		n, err = whole()
		next.Risk.PartialPoints = int64(n)
	case "side":
		next.Signals.Side = value
	case "entry":
		next.Signals.Entry = value
	case "just_percent":
		next.Signals.JustPercent, err = number()
	case "just_bars":
		next.Signals.JustBars, err = whole()
	case "just_mode":
		next.Signals.JustMode = value
	case "velez_position":
		next.Signals.VelezPosition = value
	case "velez_tight":
		next.Signals.VelezTight, err = number()
	case "velez_wide":
		next.Signals.VelezWide, err = number()
	case "velez_bars":
		next.Signals.VelezBars, err = whole()
	case "max_bars":
		next.Risk.MaxBars, err = whole()
	case "regime_days":
		next.Risk.RegimeDays, err = whole()
	case "regime_min_range_pct":
		next.Risk.RegimeMinRangePct, err = number()
	case "orb_start":
		next.Signals.OrbStart = value
	case "orb_minutes":
		next.Signals.OrbMinutes, err = whole()
	case "trail_bars":
		next.Risk.TrailBars, err = whole()
	case "trail_frame":
		next.Risk.TrailFrame = value
	case "trail_offset_points":
		next.Risk.TrailOffsetPoints, err = whole()
	case "pyramid_adds":
		next.Risk.PyramidAdds, err = whole()
	case "pyramid_step_r":
		next.Risk.PyramidStepR, err = number()
	case "breakeven_r":
		next.Risk.BreakevenR, err = number()
	case "trail_r":
		next.Risk.TrailR, err = number()
	case "partial_r":
		next.Risk.PartialR, err = number()
	case "partial_contracts":
		next.Risk.PartialContracts, err = whole()
	case "max_vwap_atr":
		next.Signals.MaxVWAPATR, err = number()
	case "edge_atr":
		next.Signals.EdgeATR, err = number()
	case "edge_bars":
		next.Signals.EdgeBars, err = whole()
	case "rsi_limit":
		next.Signals.RSILimit, err = whole()
	case "trigger_frame":
		next.Signals.TriggerFrame = value
	case "stop_frame":
		next.Signals.StopFrame = value
	case "first_candle":
		next.Signals.FirstCandle = value
	case "target_mode":
		next.Risk.TargetMode = value
	case "stop_mode":
		next.Risk.StopMode = value
	case "stop_offset_points":
		next.Risk.StopOffsetPoints, err = whole()
	case "cooldown_minutes":
		next.CooldownMinutes, err = whole()
	default:
		frame, ok := strings.CutPrefix(key, "frames.")
		if !ok {
			return fmt.Errorf("%s cannot be tried", key)
		}
		frames := make(map[string][]string, len(s.Signals.Frames))
		for k, v := range s.Signals.Frames {
			frames[k] = v
		}
		if value == "off" {
			delete(frames, frame)
		} else {
			frames[frame] = strings.Split(value, "+")
		}
		next.Signals.Frames = frames
	}
	if err != nil {
		return fmt.Errorf("%s: %q is not a number", key, value)
	}
	if err := next.Validate(); err != nil {
		return err
	}
	*s = next
	return nil
}
