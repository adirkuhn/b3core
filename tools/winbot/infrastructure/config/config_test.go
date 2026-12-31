package config_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/adirkuhn/b3core/tools/winbot/domain/market"
	"github.com/adirkuhn/b3core/tools/winbot/domain/risk"
	"github.com/adirkuhn/b3core/tools/winbot/domain/signal"
	"github.com/adirkuhn/b3core/tools/winbot/infrastructure/config"
)

func TestDefaultIsValidSimulation(t *testing.T) {
	d := config.Default()
	if err := d.Validate(); err != nil {
		t.Fatalf("Validate() error = %v", err)
	}
	cfg, err := d.Engine(time.Date(2026, 12, 29, 14, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Mode != config.Simulation || cfg.Symbol != "WING27" || cfg.Limits.RiskPerTrade != risk.Reais(100) || cfg.MinConfidence != 80 {
		t.Errorf("engine config = %+v", cfg)
	}
	if cfg.Limits.RewardRisk != 3 || cfg.TriggerFrame != market.M1 || len(cfg.Rules.Frames) != 7 || cfg.AdvisorOptional {
		t.Errorf("engine config = %+v", cfg)
	}
}

func TestSaveThenLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "winbot.yaml")
	s := config.Default()
	s.Risk.MaxDailyLoss = "450,50"
	s.Advisor.Provider = "gemini"
	s.Advisor.Model = "gemini-test"
	if err := config.Save(path, s); err != nil {
		t.Fatal(err)
	}
	got, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.Risk.MaxDailyLoss != "450,50" || got.Advisor.Model != "gemini-test" {
		t.Errorf("loaded = %+v", got)
	}
	raw, _ := os.ReadFile(path)
	if strings.Contains(strings.ToLower(string(raw)), "api_key") {
		t.Error("the file has a key field")
	}
}

func TestLoadRefusesUnknownKeys(t *testing.T) {
	path := filepath.Join(t.TempDir(), "winbot.yaml")
	_ = os.WriteFile(path, []byte("risk:\n  max_daily_los: \"50\"\n"), 0o600)
	if _, err := config.Load(path); err == nil {
		t.Error("a typo was accepted")
	}
}

func TestValidateRefuses(t *testing.T) {
	bad := map[string]func(*config.Settings){
		"mode":            func(s *config.Settings) { s.Mode = "paper" },
		"live without ai": func(s *config.Settings) { s.Mode = config.Live; s.Advisor.Provider = "none" },
		"gemini no model": func(s *config.Settings) { s.Advisor.Provider = "gemini" },
		"confidence":      func(s *config.Settings) { s.Advisor.MinConfidence = 40 },
		"symbol":          func(s *config.Settings) { s.Symbol = "PETR4" },
		"money":           func(s *config.Settings) { s.Risk.RiskPerTrade = "cem" },
		"daily < trade":   func(s *config.Settings) { s.Risk.MaxDailyLoss = "50" },
		"reward":          func(s *config.Settings) { s.Risk.RewardRisk = 0.5 },
		"frame":           func(s *config.Settings) { s.Signals.Frames["3m"] = []string{"trend"} },
		"sign":            func(s *config.Settings) { s.Signals.Frames["5m"] = []string{"astrology"} },
		"trigger":         func(s *config.Settings) { s.Signals.TriggerFrame = "15m" },
		"session":         func(s *config.Settings) { s.Session.Close = "08:00" },
		"flatten":         func(s *config.Settings) { s.Session.FlattenBeforeCloseMinutes = 60 },
		"poll":            func(s *config.Settings) { s.MT5.PollMillis = 10 },
		"advisor pause":   func(s *config.Settings) { s.Advisor.CooldownMinutes = 121 },
		"vwap stretch":    func(s *config.Settings) { s.Signals.MaxVWAPATR = -1 },
		"rsi limit":       func(s *config.Settings) { s.Signals.RSILimit = 40 },
	}
	for name, edit := range bad {
		s := config.Default()
		edit(&s)
		if err := s.Validate(); err == nil {
			t.Errorf("%s: Validate() error = nil", name)
		}
	}
	none := config.Default()
	none.Advisor.Provider = "none"
	if err := none.Validate(); err != nil {
		t.Errorf("none in simulation: %v", err)
	}
	if cfg, _ := none.Engine(time.Now()); !cfg.AdvisorOptional {
		t.Error("none in simulation is not optional")
	}
	if cfg, _ := config.Default().Engine(time.Now()); cfg.AdvisorCooldown != 5*time.Minute || cfg.Stretch.MaxVWAPATR != 1 || cfg.Stretch.RSILimit != 70 {
		t.Errorf("advisor pause = %v, stretch %+v", cfg.AdvisorCooldown, cfg.Stretch)
	}
	pull := config.Default()
	pull.Signals.Frames["1m"] = []string{"trend", "pullback"}
	off := config.Default()
	off.Signals.MaxVWAPATR, off.Signals.RSILimit = 0, 0
	if err := pull.Validate(); err != nil {
		t.Errorf("pullback: %v", err)
	}
	if err := off.Validate(); err != nil {
		t.Errorf("no stretch limits: %v", err)
	}
}

// The file points to the app, where everything is set.
func TestSavedHeaderPointsToTheApp(t *testing.T) {
	path := filepath.Join(t.TempDir(), "winbot.yaml")
	if err := config.Save(path, config.Default()); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	head := strings.SplitN(string(data), "\n", 2)[0]
	if strings.Contains(head, "save-key") || !strings.Contains(head, "Settings tab") {
		t.Errorf("header = %q", head)
	}
}

// A frame left out of the file is off, as the app shows it, and stays off.
func TestFrameTurnedOffStaysOff(t *testing.T) {
	path := filepath.Join(t.TempDir(), "winbot.yaml")
	s := config.Default()
	delete(s.Signals.Frames, "5s")
	if err := config.Save(path, s); err != nil {
		t.Fatal(err)
	}
	got, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, on := got.Signals.Frames["5s"]; on || len(got.Signals.Frames) != len(s.Signals.Frames) {
		t.Errorf("frames = %v", got.Signals.Frames)
	}
	// With no frames section at all, the defaults apply.
	if err := os.WriteFile(path, []byte("mode: simulation\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := config.Load(path); err != nil || len(got.Signals.Frames) != len(config.Default().Signals.Frames) {
		t.Errorf("frames = %v, %v", got.Signals.Frames, err)
	}
}

func TestWithChangesOneSettingForATry(t *testing.T) {
	s := config.Default()
	for key, value := range map[string]string{"reward_risk": "1,5", "max_stop_points": "450", "atr_multiplier": "2",
		"max_vwap_atr": "0", "rsi_limit": "75", "stop_frame": "5m", "frames.1m": "trend+pullback", "frames.30s": "off"} {
		if err := s.With(key, value); err != nil {
			t.Fatalf("With(%s, %s) = %v", key, value, err)
		}
	}
	if s.Risk.RewardRisk != 1.5 || s.Risk.MaxStopPoints != 450 || s.Risk.ATRMultiplier != 2 || s.Signals.MaxVWAPATR != 0 ||
		s.Signals.RSILimit != 75 || s.Signals.StopFrame != "5m" || strings.Join(s.Signals.Frames["1m"], ",") != "trend,pullback" {
		t.Errorf("settings = %+v", s)
	}
	if _, on := s.Signals.Frames["30s"]; on {
		t.Error("30s still on")
	}
	if len(config.Default().Signals.Frames["1m"]) != 4 {
		t.Error("the try changed the defaults")
	}
	for key, value := range map[string]string{"risk_per_trade": "1000", "reward_risk": "x", "frames.3m": "trend"} {
		if err := s.With(key, value); err == nil {
			t.Errorf("With(%s, %s) = nil", key, value)
		}
	}
}

func TestThePartialIsSetAndTried(t *testing.T) {
	s := config.Default()
	if l, _ := s.Limits(); l.PartialR != 0 || l.PartialContracts != 1 {
		t.Errorf("default partial = %v of %d, want off", l.PartialR, l.PartialContracts)
	}
	for key, value := range map[string]string{"max_contracts": "2", "partial_r": "1", "partial_contracts": "1"} {
		if err := s.With(key, value); err != nil {
			t.Fatalf("With(%s) = %v", key, err)
		}
	}
	l, err := s.Limits()
	if err != nil || l.PartialR != 1 || l.PartialContracts != 1 || l.MaxContracts != 2 {
		t.Errorf("limits = %+v, %v", l, err)
	}
	if err := s.With("partial_contracts", "2"); err == nil {
		t.Error("a partial of every contract was taken")
	}
}

func TestTheHoursOfTheSessionAreTried(t *testing.T) {
	s := config.Default()
	for key, value := range map[string]string{"blackouts": "09:00-10:00+11:00-12:00", "no_entry_first_minutes": "30", "no_entry_last_minutes": "60"} {
		if err := s.With(key, value); err != nil {
			t.Fatalf("With(%s) = %v", key, err)
		}
	}
	if strings.Join(s.Session.Blackouts, ",") != "09:00-10:00,11:00-12:00" || s.Session.NoEntryFirstMinutes != 30 || s.Session.NoEntryLastMinutes != 60 {
		t.Errorf("session = %+v", s.Session)
	}
	if err := s.With("blackouts", "9h-10h"); err == nil {
		t.Error("a bad blackout was taken")
	}
	if err := s.With("blackouts", "none"); err != nil || len(s.Session.Blackouts) != 0 {
		t.Errorf("blackouts none = %v, %v", s.Session.Blackouts, err)
	}
}

func TestTheMovesOfTheStopAreSetAndTried(t *testing.T) {
	s := config.Default()
	if err := s.With("breakeven_r", "1,5"); err != nil {
		t.Fatal(err)
	}
	if err := s.With("trail_r", "2"); err != nil {
		t.Fatal(err)
	}
	if l, err := s.Limits(); err != nil || l.BreakevenR != 1.5 || l.TrailR != 2 {
		t.Errorf("limits = %+v, %v", l, err)
	}
	if err := s.With("trail_r", "3"); err == nil {
		t.Error("a trail at the target was taken")
	}
}

func TestTheTopAndBottomFilterIsSetAndTried(t *testing.T) {
	s := config.Default()
	if err := s.With("edge_atr", "0,5"); err != nil {
		t.Fatal(err)
	}
	if err := s.With("edge_bars", "12"); err != nil {
		t.Fatal(err)
	}
	cfg, err := s.Engine(time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC))
	if err != nil || cfg.Stretch.EdgeATR != 0.5 || cfg.Stretch.EdgeBars != 12 {
		t.Errorf("stretch = %+v, %v", cfg.Stretch, err)
	}
	for key, value := range map[string]string{"edge_atr": "-1", "edge_bars": "500"} {
		if err := s.With(key, value); err == nil {
			t.Errorf("With(%s, %s) was taken", key, value)
		}
	}
}

func TestAStrategySavedChangesTheSettingsItRuns(t *testing.T) {
	path := filepath.Join(t.TempDir(), "winbot.yaml")
	s := config.Default()
	s.Strategies = map[string]string{
		"hours-1.5r": "no_entry_first_minutes=60 blackouts=11:00-12:00 reward_risk=1,5",
		"5m-only":    "frames.1m=off stop_frame=5m",
	}
	s.Strategy = "hours-1.5r"
	if err := config.Save(path, s); err != nil {
		t.Fatal(err)
	}
	got, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.Risk.RewardRisk != 3 || got.Strategy != "hours-1.5r" || len(got.Strategies) != 2 {
		t.Errorf("the saved settings changed: %+v", got.Risk)
	}
	l, err := got.Limits()
	if err != nil || l.RewardRisk != 1.5 {
		t.Errorf("limits of the strategy = %v, %v", l.RewardRisk, err)
	}
	cfg, err := got.Engine(time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC))
	if err != nil || cfg.Limits.RewardRisk != 1.5 {
		t.Fatalf("engine = %v, %v", cfg.Limits.RewardRisk, err)
	}
	if ok, why := cfg.Schedule.CanEnter(time.Date(2026, 12, 29, 14, 30, 0, 0, time.UTC)); ok {
		t.Error("the blackout of the strategy does not hold") // 11:30 in Brasília
	} else if why != "blackout for news" {
		t.Errorf("why = %s", why)
	}
	if err := got.With("strategy", "5m-only"); err != nil {
		t.Fatal(err)
	}
	if rules, _, stop, _ := got.Rules(); stop != market.M5 || rules.Frames[market.M1] != nil || rules.Frames[market.M5] == nil {
		t.Errorf("rules of 5m-only = %+v, stop %s", rules.Frames, stop)
	}
	if err := got.With("strategy", "none"); err != nil || got.Strategy != "" {
		t.Errorf("strategy none = %q, %v", got.Strategy, err)
	}
	for name, change := range map[string]func(*config.Settings){
		"unknown":       func(s *config.Settings) { s.Strategy = "nope" },
		"bad change":    func(s *config.Settings) { s.Strategies["bad"] = "reward_risk=0" },
		"bad name":      func(s *config.Settings) { s.Strategies["a b/c"] = "reward_risk=2" },
		"not a setting": func(s *config.Settings) { s.Strategies["x"] = "magic_number=1" },
	} {
		s := got
		s.Strategies = map[string]string{"ok": "reward_risk=2"}
		change(&s)
		if s.Validate() == nil {
			t.Errorf("%s was taken", name)
		}
	}
}

func TestTheOrderStrategyInPointsAndTheSide(t *testing.T) {
	s := config.Default()
	s, err := config.Apply(s, "side=short min_stop_points=80 max_stop_points=80 max_contracts=2 target_points=200 partial_points=50 partial_contracts=1")
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := s.Engine(time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC))
	if err != nil || cfg.Side != signal.Short || cfg.Limits.TargetPoints != 200 || cfg.Limits.PartialPoints != 50 {
		t.Errorf("engine = %+v, %v", cfg.Limits, err)
	}
	if err := s.With("side", "up"); err == nil {
		t.Error("a bad side was taken")
	}
}

// A try names a saved strategy and changes it: its other keys win over the
// strategy, wherever the strategy is named in it.
func TestATryChangesTheStrategyItNames(t *testing.T) {
	s := config.Default()
	s.Strategies = map[string]string{"hours": "no_entry_first_minutes=60 reward_risk=1,5"}
	for _, try := range []string{"strategy=hours no_entry_first_minutes=5", "no_entry_first_minutes=5 strategy=hours"} {
		got, err := config.Try(s, try)
		if err != nil {
			t.Fatal(err)
		}
		if got.Session.NoEntryFirstMinutes != 5 || got.Risk.RewardRisk != 1.5 || got.Strategy != "" {
			t.Errorf("%q: first %d, reward %v, strategy %q", try, got.Session.NoEntryFirstMinutes, got.Risk.RewardRisk, got.Strategy)
		}
	}
	if _, err := config.Try(s, "strategy=none-saved"); err == nil {
		t.Error("a strategy not saved was tried")
	}
	if got, _ := config.Try(s, "reward_risk=2"); got.Risk.RewardRisk != 2 {
		t.Errorf("a try without a strategy = %v", got.Risk.RewardRisk)
	}
}

func TestTheMoneyAndTheLimitsOfADayCanBeTried(t *testing.T) {
	s, err := config.Apply(config.Default(), "risk_per_trade=150 max_daily_loss=450,50 max_trades=4 max_consecutive_losses=2")
	if err != nil {
		t.Fatal(err)
	}
	l, err := s.Limits()
	if err != nil {
		t.Fatal(err)
	}
	if l.RiskPerTrade != risk.Reais(150) || l.MaxDailyLoss != risk.Cents(45050) || l.MaxTrades != 4 || l.MaxConsecutiveLosses != 2 {
		t.Errorf("limits = %+v", l)
	}
	if _, err := config.Apply(config.Default(), "risk_per_trade=abc"); err == nil {
		t.Error("a risk that is not money was taken")
	}
}

func TestTheLevelsOfTheDayAimTheTargetAndPlaceTheStop(t *testing.T) {
	d := config.Default()
	cfg, err := d.Engine(time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC))
	if err != nil || cfg.FirstCandle != market.M5 || cfg.Limits.TargetAtLevel || cfg.Limits.StopAtLevel {
		t.Fatalf("default = %v %v %v, %v", cfg.FirstCandle, cfg.Limits.TargetAtLevel, cfg.Limits.StopAtLevel, err)
	}
	s, err := config.Apply(d, "target_mode=level stop_mode=first_candle first_candle=15m")
	if err != nil {
		t.Fatal(err)
	}
	cfg, err = s.Engine(time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC))
	if err != nil || cfg.FirstCandle != market.M15 || !cfg.Limits.TargetAtLevel || !cfg.Limits.StopAtLevel {
		t.Errorf("levels = %v %v %v, %v", cfg.FirstCandle, cfg.Limits.TargetAtLevel, cfg.Limits.StopAtLevel, err)
	}
	for _, bad := range []string{"target_mode=far", "stop_mode=level", "first_candle=7m"} {
		if _, err := config.Apply(d, bad); err == nil {
			t.Errorf("%s was taken", bad)
		}
	}
}

// A try runs its own settings: a saved strategy it does not name, which
// would not hold over them, does not stop it.
func TestATryIsNotStoppedByAStrategyItDoesNotRun(t *testing.T) {
	s := config.Default()
	s.Strategies = map[string]string{"trail": "trail_r=2"}
	got, err := config.Try(s, "reward_risk=2")
	if err != nil || got.Risk.RewardRisk != 2 {
		t.Errorf("try = %v, %v", got.Risk.RewardRisk, err)
	}
}

func TestTheTargetOfADayIsASetting(t *testing.T) {
	s, err := config.Apply(config.Default(), "daily_target=400")
	if err != nil {
		t.Fatal(err)
	}
	if l, err := s.Limits(); err != nil || l.DailyTarget != risk.Reais(400) {
		t.Errorf("limits = %v, %v", l.DailyTarget, err)
	}
	if l, _ := config.Default().Limits(); l.DailyTarget != 0 {
		t.Errorf("default target = %v", l.DailyTarget)
	}
}

func TestTheStopBehindTheBarAndTheRoomToALevel(t *testing.T) {
	s, err := config.Apply(config.Default(), "target_mode=room stop_mode=bar frames.5m=upbar")
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := s.Engine(time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC))
	if err != nil || cfg.StopBar != 1 || !cfg.Limits.StopAtLevel || !cfg.Limits.RoomToLevel || cfg.Limits.TargetAtLevel {
		t.Errorf("bar and room = %v %v %v %v, %v", cfg.StopBar, cfg.Limits.StopAtLevel, cfg.Limits.RoomToLevel, cfg.Limits.TargetAtLevel, err)
	}
	if _, err := config.Apply(config.Default(), "frames.5m=upbar_close"); err != nil {
		t.Errorf("upbar_close: %v", err)
	}
}

func TestTheEntryOnTheBreakAndTheSignJust(t *testing.T) {
	cfg, err := config.Default().Engine(time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC))
	if err != nil || cfg.EntryOnBreak || cfg.Just != (signal.JustRule{Percent: 1, Bars: 12}) {
		t.Fatalf("default = %v %+v, %v", cfg.EntryOnBreak, cfg.Just, err)
	}
	s, err := config.Apply(config.Default(), "entry=break frames.5m=just just_percent=0,8 just_bars=6 just_mode=confirm")
	if err != nil {
		t.Fatal(err)
	}
	cfg, err = s.Engine(time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC))
	if err != nil || !cfg.EntryOnBreak || cfg.Just != (signal.JustRule{Percent: 0.8, Bars: 6, Confirm: true}) {
		t.Errorf("break and just = %v %+v, %v", cfg.EntryOnBreak, cfg.Just, err)
	}
	for _, bad := range []string{"entry=open", "just_mode=maybe", "just_percent=-1", "just_bars=-1"} {
		if _, err := config.Apply(config.Default(), bad); err == nil {
			t.Errorf("%s was taken", bad)
		}
	}
}

func TestTheStopBehindTheBarBeforeTheLastAndALadderOfTargets(t *testing.T) {
	s, err := config.Apply(config.Default(), "partial_r=0 max_contracts=3 target_mode=ladder stop_mode=prev_bar stop_offset_points=20 frames.5m=level_bar")
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := s.Engine(time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC))
	if err != nil || cfg.StopBar != 2 || !cfg.Limits.StopAtLevel || !cfg.Limits.Ladder || cfg.Limits.StopOffset != 20 {
		t.Errorf("prev bar and ladder = %v %v %v %v, %v", cfg.StopBar, cfg.Limits.StopAtLevel, cfg.Limits.Ladder, cfg.Limits.StopOffset, err)
	}
	if _, err := config.Apply(config.Default(), "stop_offset_points=-5"); err == nil {
		t.Error("a negative offset was taken")
	}
}

func TestTheSignVelezAndTheExitAfterBars(t *testing.T) {
	at := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	cfg, err := config.Default().Engine(at)
	if err != nil || cfg.MaxHold != 0 || cfg.Velez != (signal.VelezRule{Position: 1, Tight: 1, Wide: 3, Bars: 6}) {
		t.Fatalf("default = %v %+v, %v", cfg.MaxHold, cfg.Velez, err)
	}
	s, err := config.Apply(config.Default(), "trigger_frame=5m frames.5m=velez velez_position=both velez_tight=0,5 velez_wide=4 velez_bars=3 max_bars=8")
	if err != nil {
		t.Fatal(err)
	}
	cfg, err = s.Engine(at)
	if err != nil || cfg.MaxHold != 40*time.Minute || cfg.Velez != (signal.VelezRule{Tight: 0.5, Wide: 4, Bars: 3}) {
		t.Errorf("velez = %v %+v, %v", cfg.MaxHold, cfg.Velez, err)
	}
	s, err = config.Apply(config.Default(), "trigger_frame=2m stop_frame=2m frames.2m=velez max_bars=8")
	if err != nil {
		t.Fatal(err)
	}
	if cfg, err = s.Engine(at); err != nil || cfg.TriggerFrame != market.M2 || cfg.MaxHold != 16*time.Minute || len(cfg.Rules.Frames[market.M2]) != 1 {
		t.Errorf("2m = %v %v %v, %v", cfg.TriggerFrame, cfg.MaxHold, cfg.Rules.Frames, err)
	}
	for _, bad := range []string{"velez_position=2", "velez_tight=-1", "velez_wide=0", "velez_bars=0", "max_bars=-1"} {
		if _, err := config.Apply(config.Default(), bad); err == nil {
			t.Errorf("%s was taken", bad)
		}
	}
}

func TestTheTrailByBarsAndTheTradeWithoutATarget(t *testing.T) {
	at := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	cfg, err := config.Default().Engine(at)
	if err != nil || cfg.TrailBars != 0 || cfg.Limits.NoTarget {
		t.Fatalf("default = %d %v, %v", cfg.TrailBars, cfg.Limits.NoTarget, err)
	}
	s, err := config.Apply(config.Default(), "target_mode=none trail_bars=6 trail_offset_points=10")
	if err != nil {
		t.Fatal(err)
	}
	cfg, err = s.Engine(at)
	if err != nil || !cfg.Limits.NoTarget || cfg.TrailBars != 6 || cfg.TrailFrame != market.M5 || cfg.TrailOffset != 10 {
		t.Errorf("trail = %d %v %d, no target %v, %v", cfg.TrailBars, cfg.TrailFrame, cfg.TrailOffset, cfg.Limits.NoTarget, err)
	}
	s, err = config.Apply(config.Default(), "trail_bars=4 trail_frame=1m")
	if err != nil {
		t.Fatal(err)
	}
	if cfg, err = s.Engine(at); err != nil || cfg.TrailFrame != market.M1 || cfg.TrailOffset != 5 {
		t.Errorf("1m trail = %v %d, %v", cfg.TrailFrame, cfg.TrailOffset, err)
	}
	for _, bad := range []string{"trail_bars=-1", "trail_bars=101", "trail_frame=3m", "trail_offset_points=-1", "target_mode=nada"} {
		if _, err := config.Apply(config.Default(), bad); err == nil {
			t.Errorf("%s was taken", bad)
		}
	}
}

func TestTheStopAtTheMiddleOfTheOpeningRange(t *testing.T) {
	s, err := config.Apply(config.Default(), "stop_mode=range_mid first_candle=30m")
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := s.Engine(time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC))
	if err != nil || !cfg.StopMid || !cfg.Limits.StopAtLevel || cfg.StopBar != 0 {
		t.Errorf("range_mid = mid %v level %v bar %d, %v", cfg.StopMid, cfg.Limits.StopAtLevel, cfg.StopBar, err)
	}
}

func TestTheRegimeOfTheLastSessions(t *testing.T) {
	at := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	cfg, err := config.Default().Engine(at)
	if err != nil || cfg.RegimeMinRange != 0 || cfg.RegimeDays != 10 {
		t.Fatalf("default = %d %v, %v", cfg.RegimeDays, cfg.RegimeMinRange, err)
	}
	s, err := config.Apply(config.Default(), "regime_days=5 regime_min_range_pct=1,45")
	if err != nil {
		t.Fatal(err)
	}
	if cfg, err = s.Engine(at); err != nil || cfg.RegimeDays != 5 || cfg.RegimeMinRange != 1.45 {
		t.Errorf("regime = %d %v, %v", cfg.RegimeDays, cfg.RegimeMinRange, err)
	}
	for _, bad := range []string{"regime_days=0", "regime_days=31", "regime_min_range_pct=-1", "regime_min_range_pct=11"} {
		if _, err := config.Apply(config.Default(), bad); err == nil {
			t.Errorf("%s was taken", bad)
		}
	}
}

func TestTheRangeOfTheMorning(t *testing.T) {
	at := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	cfg, err := config.Default().Engine(at)
	if err != nil || cfg.RangeMinutes != 0 {
		t.Fatalf("default = %d, %v", cfg.RangeMinutes, err)
	}
	s, err := config.Apply(config.Default(), "orb_minutes=30 orb_start=10:00 stop_mode=range")
	if err != nil {
		t.Fatal(err)
	}
	cfg, err = s.Engine(at)
	if err != nil || cfg.RangeFrom != time.Hour || cfg.RangeMinutes != 30 || !cfg.StopRange || !cfg.Limits.StopAtLevel {
		t.Errorf("range = %v %d %v %v, %v", cfg.RangeFrom, cfg.RangeMinutes, cfg.StopRange, cfg.Limits.StopAtLevel, err)
	}
	if s, err = config.Apply(config.Default(), "orb_minutes=15"); err != nil {
		t.Fatal(err)
	}
	if cfg, err = s.Engine(at); err != nil || cfg.RangeFrom != 0 || cfg.RangeMinutes != 15 {
		t.Errorf("from the open = %v %d, %v", cfg.RangeFrom, cfg.RangeMinutes, err)
	}
	for _, bad := range []string{"orb_minutes=30 orb_start=08:00", "orb_start=10:00", "orb_minutes=7", "orb_minutes=185", "orb_start=10h"} {
		if _, err := config.Apply(config.Default(), bad); err == nil {
			t.Errorf("%s was taken", bad)
		}
	}
}

func TestThePyramidAddsContractsInFavour(t *testing.T) {
	at := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	cfg, err := config.Default().Engine(at)
	if err != nil || cfg.PyramidAdds != 0 || cfg.PyramidStepR != 1 {
		t.Fatalf("default = %d %v, %v", cfg.PyramidAdds, cfg.PyramidStepR, err)
	}
	s, err := config.Apply(config.Default(), "pyramid_adds=2 pyramid_step_r=1,5")
	if err != nil {
		t.Fatal(err)
	}
	if cfg, err = s.Engine(at); err != nil || cfg.PyramidAdds != 2 || cfg.PyramidStepR != 1.5 {
		t.Errorf("pyramid = %d %v, %v", cfg.PyramidAdds, cfg.PyramidStepR, err)
	}
	for _, bad := range []string{"pyramid_adds=-1", "pyramid_adds=6", "pyramid_step_r=0,1", "pyramid_step_r=6"} {
		if _, err := config.Apply(config.Default(), bad); err == nil {
			t.Errorf("%s was taken", bad)
		}
	}
}
