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
}
