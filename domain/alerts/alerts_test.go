package alerts_test

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/domain/alerts"
	"github.com/adirkuhn/b3core/domain/chart"
)

func TestARuleIsCheckedAndTidied(t *testing.T) {
	user := uuid.New()
	got, err := alerts.NewRule(user, alerts.RuleInput{Bullish: true, Tickers: []string{"VALE3", "PETR4", "VALE3"}})
	if err != nil || !slices.Equal(got.Tickers, []string{"PETR4", "VALE3"}) || got.UserID != user {
		t.Errorf("NewRule() = %+v, %v", got, err)
	}
	many := make([]string, alerts.MaxTickers+1)
	for i := range many {
		many[i] = "ABC" + string(rune('A'+i%26)) + string(rune('3'+i/26))
	}
	for name, in := range map[string]alerts.RuleInput{
		"no direction":  {Tickers: []string{"PETR4"}},
		"bad ticker":    {Bullish: true, Tickers: []string{"petr4"}},
		"option ticker": {Bullish: true, Tickers: []string{"PETRA330"}},
		"too many":      {Bearish: true, Tickers: many},
		"empty ticker":  {Bearish: true, Tickers: []string{""}},
	} {
		if _, err := alerts.NewRule(user, in); !errors.Is(err, alerts.ErrInvalidRule) {
			t.Errorf("%s: error = %v", name, err)
		}
	}
}

func TestARuleMatchesTheSignalsItAsksFor(t *testing.T) {
	all := alerts.Rule{Bullish: true, Bearish: true, OnConfirm: true}
	bullish := alerts.Rule{Bullish: true, Tickers: []string{"PETR4"}}
	for name, tc := range map[string]struct {
		rule      alerts.Rule
		ticker    string
		direction chart.Direction
		kind      chart.SignalKind
		want      bool
	}{
		"everything":            {all, "VALE3", chart.Bearish, chart.SignalConfirmed, true},
		"its ticker":            {bullish, "PETR4", chart.Bullish, chart.SignalDetected, true},
		"another ticker":        {bullish, "VALE3", chart.Bullish, chart.SignalDetected, false},
		"another direction":     {bullish, "PETR4", chart.Bearish, chart.SignalDetected, false},
		"no confirmation asked": {bullish, "PETR4", chart.Bullish, chart.SignalConfirmed, false},
	} {
		if got := tc.rule.Matches(tc.ticker, tc.direction, tc.kind); got != tc.want {
			t.Errorf("%s: Matches() = %v", name, got)
		}
	}
}

func TestANotificationReadsAsAMessage(t *testing.T) {
	n := alerts.Notification{Kind: chart.SignalDetected, Ticker: "PETR4", Setup: chart.RSIEarlyBreakout, Direction: chart.Bullish,
		Date: time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC), Level: 38.5}
	got := n.Message("https://b3.example.com")
	for _, want := range []string{"PETR4", "rompimento antecipado do IFR", "alta", "23/12/2026", "acima de 38,50",
		"https://b3.example.com/assets/PETR4", "Não é recomendação"} {
		if !strings.Contains(got, want) {
			t.Errorf("message %q lacks %q", got, want)
		}
	}
	n.Kind, n.Direction, n.ConfirmedOn = chart.SignalConfirmed, chart.Bearish, new(time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC))
	got = n.Message("")
	for _, want := range []string{"confirmou", "baixa", "abaixo de 38,50", "24/12/2026"} {
		if !strings.Contains(got, want) {
			t.Errorf("message %q lacks %q", got, want)
		}
	}
	if strings.Contains(got, "/assets/") {
		t.Errorf("a message without a site links nowhere: %q", got)
	}
}

func TestALinkingCodeIsRandomAndHashed(t *testing.T) {
	a, hashA, err := alerts.NewCode()
	if err != nil {
		t.Fatal(err)
	}
	b, _, _ := alerts.NewCode()
	if a == b || len(a) < 20 || len(a) > 64 || strings.ContainsAny(a, "+/=") || len(hashA) != 32 || !slices.Equal(alerts.HashCode(a), hashA) {
		t.Errorf("codes %q %q, hash %x", a, b, hashA)
	}
}

func TestTheBotLink(t *testing.T) {
	if got, ok := alerts.BotLink("b3core_bot", "abc-_1"); !ok || got != "https://t.me/b3core_bot?start=abc-_1" {
		t.Errorf("BotLink() = %q, %v", got, ok)
	}
	for _, username := range []string{"", "bot", "b3core bot", "x/../y", strings.Repeat("a", 33)} {
		if _, ok := alerts.BotLink(username, "abc"); ok {
			t.Errorf("%q makes a link", username)
		}
	}
}

func TestStartCommand(t *testing.T) {
	for text, want := range map[string]string{"/start abc-_9": "abc-_9", "/start": "", "/start a b": "", "hello": "", "/start ab$": ""} {
		if got := alerts.StartCode(text); got != want {
			t.Errorf("StartCode(%q) = %q, want %q", text, got, want)
		}
	}
}
