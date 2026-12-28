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
		"nothing":       {Tickers: []string{"PETR4"}},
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

func TestARuleMayAskOnlyForTheWatchlist(t *testing.T) {
	got, err := alerts.NewRule(uuid.New(), alerts.RuleInput{WatchIdeas: true})
	if err != nil || !got.WatchIdeas || got.Bullish {
		t.Errorf("NewRule() = %+v, %v", got, err)
	}
	if !alerts.DefaultRule.WatchLevels || !alerts.DefaultRule.WatchSetups || !alerts.DefaultRule.WatchIdeas ||
		alerts.DefaultRule.Telegram || alerts.DefaultRule.Bullish || alerts.DefaultRule.Bearish {
		t.Errorf("DefaultRule = %+v", alerts.DefaultRule)
	}
	if got, err := alerts.NewRule(uuid.New(), alerts.RuleInput{Journal: true}); err != nil || !got.Journal || !alerts.DefaultRule.Journal {
		t.Errorf("a rule for the journal alone: %+v, %v", got, err)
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
		if got := tc.rule.Matches(tc.ticker, chart.RSIEarlyBreakout, tc.direction, tc.kind); got != tc.want {
			t.Errorf("%s: Matches() = %v", name, got)
		}
	}
	// The rule is about the breakouts of the RSI: other setups reach only those who watch the share.
	if all.Matches("VALE3", chart.RSIDivergence, chart.Bullish, chart.SignalDetected) {
		t.Error("a rule matches a divergence")
	}
}

func TestANotificationReadsAsAMessage(t *testing.T) {
	n := alerts.Notification{Kind: alerts.Detected, Ticker: "PETR4", Setup: chart.RSIEarlyBreakout, Direction: chart.Bullish,
		Date: time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC), Level: new(38.5)}
	got := n.Message("https://b3.example.com")
	for _, want := range []string{"PETR4", "rompimento antecipado do IFR", "alta", "23/12/2026", "acima de 38,50",
		"https://b3.example.com/assets/PETR4", "Não é recomendação"} {
		if !strings.Contains(got, want) {
			t.Errorf("message %q lacks %q", got, want)
		}
	}
	n.Kind, n.Direction, n.ConfirmedOn = alerts.Confirmed, chart.Bearish, new(time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC))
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

func TestTheNotificationsOfTheWatchlistReadAsMessages(t *testing.T) {
	day := time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC)
	expiry := time.Date(2027, 1, 15, 0, 0, 0, 0, time.UTC)
	for name, tc := range map[string]struct {
		n    alerts.Notification
		want []string
	}{
		"bollinger": {alerts.Notification{Kind: alerts.Detected, Ticker: "VALE3", Setup: chart.BollingerReentry, Direction: chart.Bearish, Date: day},
			[]string{"VALE3", "retorno às bandas de Bollinger", "baixa", "23/12/2026"}},
		"buy": {alerts.Notification{Kind: alerts.LevelReached, Ticker: "PETR4", Mark: alerts.BuyBelow, Level: new(36.0), Price: new(35.8), Date: day},
			[]string{"PETR4", "mínima de 35,80", "23/12/2026", "compra", "36,00"}},
		"sell": {alerts.Notification{Kind: alerts.LevelReached, Ticker: "PETR4", Mark: alerts.SellAbove, Level: new(40.0), Price: new(40.2), Date: day},
			[]string{"máxima de 40,20", "venda", "40,00"}},
		"idea": {alerts.Notification{Kind: alerts.IdeaNew, Ticker: "BOVA11", Structure: "leveraged_fence", Cost: new(-0.4), Expiry: &expiry, Date: day},
			[]string{"BOVA11", "nova ideia", "leveraged fence", "15/01/2027", "crédito de 0,40", "/assets/BOVA11"}},
		"entry": {alerts.Notification{Kind: alerts.EntryReached, Ticker: "BOVA11", Structure: "fence", Cost: new(0.15), Level: new(0.2), Expiry: &expiry, Date: day},
			[]string{"BOVA11", "fence", "débito de 0,15", "débito de 0,20", "23/12/2026"}},
		"entry in the session": {alerts.Notification{Kind: alerts.EntryReached, Ticker: "BOVA11", Structure: "fence", Cost: new(0.15), Level: new(0.2),
			Expiry: &expiry, Date: day, Source: alerts.DelayedB3, QuotedAt: new(time.Date(2026, 12, 23, 15, 42, 0, 0, time.UTC))},
			[]string{"chegou à sua entrada às 12:42 de 23/12/2026", "cotações da B3 com 15 minutos de atraso"}},
		"level in the session": {alerts.Notification{Kind: alerts.LevelReached, Ticker: "PETR4", Mark: alerts.BuyBelow, Level: new(36.0),
			Price: new(35.8), Date: day, Source: alerts.MT5, QuotedAt: new(time.Date(2026, 12, 23, 14, 5, 0, 0, time.UTC))},
			[]string{"mínima de 35,80", "tempo real (MT5), 11:05"}},
		"entry by profit": {alerts.Notification{Kind: alerts.EntryReached, Ticker: "PETR4", Structure: "fence", Cost: new(0.15), Level: new(0.2),
			Expiry: &expiry, Date: day, Source: alerts.Profit, QuotedAt: new(time.Date(2026, 12, 23, 15, 42, 0, 0, time.UTC))},
			[]string{"chegou à sua entrada às 12:42 de 23/12/2026", "tempo real (Profit), 12:42"}},
	} {
		got := tc.n.Message("https://b3.example.com")
		for _, want := range append(tc.want, "Não é recomendação") {
			if !strings.Contains(got, want) {
				t.Errorf("%s: message %q lacks %q", name, got, want)
			}
		}
	}
}

func TestTheNotificationsOfTheJournalReadAsMessages(t *testing.T) {
	day := time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC)
	expiry := time.Date(2027, 1, 15, 0, 0, 0, 0, time.UTC)
	trade := uuid.New()
	for name, tc := range map[string]struct {
		n    alerts.Notification
		want []string
	}{
		"stop": {alerts.Notification{Kind: alerts.StopReached, Ticker: "PETR4", Structure: "bull_put_spread", TradeID: trade, Level: new(500.0),
			Price: new(-520.0), Date: day}, []string{"PETR4", "bull put spread", "stop", "perda de R$ 520,00", "R$ 500,00", "23/12/2026"}},
		"target": {alerts.Notification{Kind: alerts.TargetReached, Ticker: "PETR4", Structure: "fence", TradeID: trade, Level: new(300.0),
			Price: new(310.0), Date: day}, []string{"alvo", "ganho de R$ 310,00", "R$ 300,00"}},
		"manage": {alerts.Notification{Kind: alerts.ManagePoint, Ticker: "VALE3", Structure: "itm_gut", TradeID: trade, Level: new(60.0),
			Price: new(59.8), Date: day}, []string{"VALE3", "ponto de manejo", "60,00", "59,80"}},
		"roll": {alerts.Notification{Kind: alerts.RollDue, Ticker: "BOVA11", Structure: "itm_gut", TradeID: trade, Leg: "BOVAA160",
			Quantity: 900, Price: new(5.2), Level: new(7.1), Expiry: &expiry, Date: day},
			[]string{"BOVA11", "BOVAA160", "rolar", "15/01/2027", "compre pelo intrínseco, 5,20", "venda a nova série a pelo menos 7,10", "900"}},
		"mesh up": {alerts.Notification{Kind: alerts.MeshStep, Ticker: "BOVA11", Structure: "leveraged_fence", TradeID: trade,
			Direction: chart.Bullish, Level: new(170.0), Price: new(171.2), Date: day}, []string{"BOVA11", "outro lote", "171,20", "170,00"}},
		"mesh down": {alerts.Notification{Kind: alerts.MeshStep, Ticker: "BOVA11", Structure: "leveraged_fence", TradeID: trade,
			Direction: chart.Bearish, Level: new(160.0), Price: new(158.0), Date: day}, []string{"abaixo do primeiro lote", "encerrar", "158,00"}},
	} {
		got := tc.n.Message("https://b3.example.com")
		for _, want := range append(tc.want, "Não é recomendação", "/journal#trade-"+trade.String()) {
			if !strings.Contains(got, want) {
				t.Errorf("%s: message %q lacks %q", name, got, want)
			}
		}
	}
}

func TestAPreviewSaysItIsNotConfirmed(t *testing.T) {
	at := time.Date(2026, 12, 28, 15, 42, 0, 0, time.UTC)
	n := alerts.Notification{Kind: alerts.Previewed, Ticker: "PETR4", Date: time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC),
		Setup: chart.RSIEarlyBreakout, Direction: chart.Bullish, Level: new(43.0), Price: new(41.6), Source: alerts.Profit, QuotedAt: &at}
	got := n.Message("")
	for _, want := range []string{"Prévia (não confirmada)", "PETR4", "rompimento antecipado do IFR de alta", "a 41,60",
		"rompe acima de 43,00", "o fechamento confirma ou não", "tempo real (Profit), 12:42"} {
		if !strings.Contains(got, want) {
			t.Errorf("Message() = %q, want %q in it", got, want)
		}
	}
}
