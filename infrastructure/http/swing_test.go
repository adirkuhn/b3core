package httpapi_test

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	validator "github.com/pb33f/libopenapi-validator"

	"github.com/adirkuhn/b3core/application/market"
	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/identity"
	"github.com/adirkuhn/b3core/domain/swing"
)

type fakeSwing struct {
	*fakes
	filter swing.Filter
	reader identity.Identity
	empty  bool
}

func (f *fakeSwing) List(_ context.Context, user identity.Identity, filter swing.Filter) (market.SwingList, error) {
	f.filter, f.reader = filter, user
	if f.empty {
		return market.SwingList{}, f.err
	}
	session := calendar.Date(2026, 12, 30)
	idea := swing.Idea{Plan: swing.Plan{Setup: swing.Trend, Direction: chart.Bullish, Date: session, Entry: 40, Stop: 38, Target: 44},
		ValidUntil: calendar.Date(2027, 1, 6), Odds: swing.Odds{Rate: new(0.46), Average: new(0.3), Cases: 212, OwnCases: 5, OwnWins: 3, ToTarget: 8},
		Signs: []swing.Sign{{Name: swing.SignRSI, Agrees: true, Value: 58.2, Limit: 50}}}
	small := idea
	small.Odds = swing.Odds{Cases: 12}
	share := swing.Share{Name: "PETROBRAS PN", Liquidity: 1e9, Top: true}
	return market.SwingList{Session: session,
		Watched: []market.SwingItem{{Ticker: "PETR4", Share: share, Close: 39.8, Idea: &idea},
			{Ticker: "VALE3", Share: share, Close: 62, Missing: &swing.Missing{Cause: swing.NoSetup, Reason: chart.MidRange, Trigger: new(62.1)}},
			{Ticker: "ABCD3", Share: share, Close: 6, Missing: &swing.Missing{Cause: swing.Losing, Setup: swing.Reversal, Direction: chart.Bearish, Average: new(-0.1)}},
			{Ticker: "GONE3", Missing: &swing.Missing{Cause: swing.NotRead}}},
		MostTraded: []market.SwingItem{{Ticker: "ITUB4", Share: share, Close: 33, Idea: &small}}}, f.err
}

func TestSwingIdeasMatchTheContract(t *testing.T) {
	v, errs := validator.NewValidator(contract(t))
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	for _, tt := range []struct {
		query  string
		empty  bool
		status int
		want   []string
	}{
		{"", false, 200, []string{`"session":"2026-12-30"`, `"gain":0.1`, `"loss":0.05`, `"reward_risk":2`, `"rate":0.46`, `"cause":"no_setup"`, `"valid_until":"2027-01-06"`}},
		{"?direction=bearish&setup=false_breakout", false, 200, nil},
		{"", true, 200, []string{`{"watched":[],"most_traded":[]}`}},
		{"?direction=up", false, 400, []string{"INVALID_PARAMETER"}},
		{"?setup=x", false, 400, []string{"INVALID_PARAMETER"}},
	} {
		f := newFakes()
		f.swing.empty = tt.empty
		r, w := withSession(jsonRequest("GET", "/api/v1/swing-ideas"+tt.query, "")), httptest.NewRecorder()
		f.api(t).ServeHTTP(w, r)
		if w.Code != tt.status {
			t.Fatalf("%q: %d %s", tt.query, w.Code, w.Body)
		}
		for _, want := range tt.want {
			if !strings.Contains(w.Body.String(), want) {
				t.Errorf("%q: %s lacks %s", tt.query, w.Body, want)
			}
		}
		if tt.status == 200 && f.swing.reader != f.user {
			t.Errorf("%q: read for %+v", tt.query, f.swing.reader)
		}
		if ok, problems := v.ValidateHttpResponse(r, w.Result()); !ok {
			for _, p := range problems {
				t.Errorf("%q: %s: %s %v", tt.query, p.Message, p.Reason, p.SchemaValidationErrors)
			}
		}
	}
}
