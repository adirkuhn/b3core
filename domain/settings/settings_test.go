package settings_test

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/jobs"
	"github.com/adirkuhn/b3core/domain/settings"
	"github.com/adirkuhn/b3core/domain/strategy"
)

func TestDefinitions(t *testing.T) {
	var keys []string
	for _, d := range settings.Definitions() {
		keys = append(keys, d.Key)
		if d.Description == "" || d.URI() != "urn:b3lab:setting:"+d.Key {
			t.Errorf("%+v, URI = %s", d, d.URI())
		}
	}
	if !slices.IsSorted(keys) || len(slices.Compact(keys)) != len(keys) {
		t.Errorf("keys are not sorted and unique: %v", keys)
	}
	if _, err := settings.Find("nope"); !errors.Is(err, settings.ErrUnknownKey) {
		t.Errorf("Find() error = %v", err)
	}
	if d, err := settings.Find(settings.GoogleClientSecret); err != nil || !d.Secret {
		t.Errorf("client secret: %+v, %v", d, err)
	}
}

func TestValidate(t *testing.T) {
	for key, values := range map[string]map[string]bool{
		settings.GoogleClientID:   {"id": true, "": false, " id": false, "a\nb": false, strings.Repeat("x", 2001): false},
		settings.TrendADX:         {"25": true, "0.5": true, "101": false, "NaN": false, "x": false},
		settings.PricesTime:       {"21:00": true, "9:30": false, "24:00": false, "": false},
		settings.QuotesInterval:   {"0": true, "15": true, "4": false, "15.5": false, "121": false},
		settings.HistoryYears:     {"0": true, "2": true, "30": true, "100": true, "101": false, "-1": false, "1.5": false, "": false},
		settings.OptionYears:      {"0": true, "5": true, "100": true, "101": false, "-1": false, "": false},
		settings.MaxDebitShare:    {"0.25": true, "0.1": true, "0.5": true, "0.09": false, "0.51": false, "x": false},
		settings.DebitMinSessions: {"30": true, "10": true, "60": true, "9": false, "61": false, "30.5": false},
		settings.RateMinYield:     {"0.02": true, "0.005": true, "0.1": true, "0.004": false, "0.11": false, "": false},
		settings.QuotesTickers:    {"PETR4,VALE3": true, "petr4": false, "PETR4,": false, "../x": false},
		settings.PublicURL: {"https://b3.example.com": true, "https://b3.example.com:8443": true, "http://b3.example.com": false,
			"https://b3.example.com/": false, "https://b3.example.com/x": false, "https://u:p@b3.example.com": false,
			"https://": false, "javascript:alert(1)": false},
	} {
		d, err := settings.Find(key)
		if err != nil {
			t.Fatal(err)
		}
		for value, valid := range values {
			if err := d.Validate(value); (err == nil) != valid || err != nil && !errors.Is(err, settings.ErrInvalidValue) {
				t.Errorf("%s = %q: error = %v, want valid = %v", key, value, err, valid)
			}
		}
	}
}

func TestDefaultsAreValidAndUsed(t *testing.T) {
	for _, d := range settings.Definitions() {
		if d.Default != "" && d.Validate(d.Default) != nil {
			t.Errorf("default of %s is invalid", d.Key)
		}
	}
	none := settings.Values{}
	if got := none.Thresholds(); got != chart.DefaultThresholds {
		t.Errorf("thresholds = %+v", got)
	}
	if got := none.Schedule(); got != (jobs.Schedule{RatesAt: 570 * time.Minute, PricesAt: 21 * time.Hour, HistoryYears: 2}) || none.QuotedTickers() != nil {
		t.Errorf("schedule = %+v, tickers = %v", got, none.QuotedTickers())
	}
	today := calendar.Date(2026, 12, 22)
	if got := none.OptionsSince(today); !got.Equal(calendar.Date(2024, 12, 22)) {
		t.Errorf("options since %v", got)
	}
	if got := (settings.Values{settings.OptionYears: "0"}).OptionsSince(today); !got.Equal(today) {
		t.Errorf("no old options: since %v", got)
	}
	if got := none.Rules(); got != strategy.DefaultRules {
		t.Errorf("rules = %+v, want the defaults", got)
	}
	changed := settings.Values{settings.MaxDebitShare: "0.3", settings.DebitMinSessions: "25", settings.RateMinYield: "0.015"}
	if got := changed.Rules(); got != (strategy.Rules{MaxDebitShare: 0.3, DebitMinSessions: 25, RateMinYield: 0.015}) {
		t.Errorf("rules = %+v", got)
	}
	some := settings.Values{settings.QuotesInterval: "15", settings.QuotesTickers: "PETR4,VALE3", settings.TrendADX: "20.5"}
	if some.Schedule().QuotesEvery != 15*time.Minute || len(some.QuotedTickers()) != 2 || some.Thresholds().TrendADX != 20.5 {
		t.Errorf("values are ignored: %+v", some.Schedule())
	}
}
