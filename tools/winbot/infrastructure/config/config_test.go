package config_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/adirkuhn/b3core/tools/winbot/domain/market"
	"github.com/adirkuhn/b3core/tools/winbot/domain/risk"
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
		"frame":           func(s *config.Settings) { s.Signals.Frames["2m"] = []string{"trend"} },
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
	for key, value := range map[string]string{"risk_per_trade": "1000", "reward_risk": "x", "frames.2m": "trend"} {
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
