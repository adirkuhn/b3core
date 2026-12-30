package advisor_test

import (
	"strings"
	"testing"
	"time"

	"github.com/adirkuhn/b3core/tools/winbot/application"
	"github.com/adirkuhn/b3core/tools/winbot/domain/market"
	"github.com/adirkuhn/b3core/tools/winbot/domain/risk"
	"github.com/adirkuhn/b3core/tools/winbot/domain/signal"
	"github.com/adirkuhn/b3core/tools/winbot/infrastructure/advisor"
)

func request() application.AdviceRequest {
	at := time.Date(2026, 12, 29, 14, 5, 0, 0, time.UTC)
	return application.AdviceRequest{
		Symbol: "WING27", At: at, Side: signal.Long, Score: 100,
		Plan: risk.Plan{Side: signal.Long, Entry: 130000, Stop: 129910, Target: 130280, Contracts: 5, Risk: risk.Cents(9250), Reward: risk.Reais(277) + 50},
		VWAP: 129800, ATR: 60,
		Frames: []application.FrameSummary{{
			Frame:  market.M5,
			Votes:  []signal.Vote{{Frame: market.M5, Check: signal.Trend, Direction: signal.Long, Detail: "EMA9 over EMA21"}},
			Recent: []market.Bar{{Start: at, Open: 129950, High: 130010, Low: 129940, Close: 130000, Volume: 1200}},
		}},
	}
}

func TestPrompt(t *testing.T) {
	p := advisor.Prompt(request())
	for _, want := range []string{"WING27", "11:05", "long of 5 contracts", "stop 129910 (90 points)", "target 130280 (280 points)", "## 5m", "trend: long", "129950 130010 129940 130000 1200", "R$ 92,50"} {
		if !strings.Contains(p, want) {
			t.Errorf("prompt has no %q:\n%s", want, p)
		}
	}
}

func TestParse(t *testing.T) {
	a, err := advisor.Parse(`{"direction":"long","confidence":84,"reasons":"aligned\u001b[31m trend\nok"}`)
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	if a.Direction != signal.Long || a.Confidence != 84 || a.Reasons != "aligned[31m trend ok" {
		t.Errorf("Parse() = %+v", a)
	}
	if a, err := advisor.Parse("```json\n{\"direction\":\"none\",\"confidence\":20,\"reasons\":\"\"}\n```"); err != nil || a.Direction != signal.None {
		t.Errorf("fenced: %+v %v", a, err)
	}
	for _, bad := range []string{
		``, `not json`, `{"direction":"long","reasons":"x"}`, `{"direction":"up","confidence":90,"reasons":""}`,
		`{"direction":"long","confidence":101,"reasons":""}`, `{"direction":"long","confidence":90,"reasons":"","size":10}`,
	} {
		if _, err := advisor.Parse(bad); err == nil {
			t.Errorf("Parse(%q) error = nil", bad)
		}
	}
}

func TestCleanBounds(t *testing.T) {
	if got := advisor.Clean(strings.Repeat("a", 1000), 10); got != strings.Repeat("a", 10) {
		t.Errorf("Clean() = %q", got)
	}
}
