package httpapi_test

import (
	"context"
	"errors"

	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	validator "github.com/pb33f/libopenapi-validator"

	appjobs "github.com/adirkuhn/b3core/application/jobs"
	appmarket "github.com/adirkuhn/b3core/application/market"
	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/jobs"
	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/pricing"
)

var (
	friday  = calendar.Date(2026, 12, 18)
	january = calendar.Date(2027, 1, 15)
	march   = calendar.Date(2027, 3, 19)
)

type fakeMarket struct {
	minutes  int
	err      error
	filter   market.AssetFilter
	to       time.Time
	limit    int
	interval chart.Interval
	adjusted bool
	expiry   time.Time
}

func sampleAsset() market.AssetBar {
	return market.AssetBar{Asset: market.Asset{Ticker: "ABCD3", ISIN: "BRABCDACNOR1", Name: "ABCD", Class: "ON NM", Kind: market.Stock},
		Bar: chart.Bar{Date: friday, Open: 10, High: 12, Low: 9, Close: 11, Volume: 5}, Average: 10, Trades: 1, Quantity: 2, Volatility: new(0.3)}
}

func sampleOption() market.OptionQuote {
	return market.OptionQuote{Ticker: "ABCDA110", Expiry: january, Date: friday, Underlying: "ABCD3", Kind: pricing.Call, Style: market.European,
		Strike: 11, Close: 1, Spot: 11, Bid: new(0.9), Valuation: &market.Valuation{Volatility: 0.3, Greeks: pricing.Greeks{Delta: 0.5}},
		OpenInterest: new(int64(400)), ReferencePremium: new(1.05), ReferenceVolatility: new(0.31)}
}

func (f *fakeMarket) Assets(_ context.Context, filter market.AssetFilter) ([]market.AssetBar, error) {
	f.filter = filter
	first, other := sampleAsset(), sampleAsset()
	first.Change, first.Closes = new(0.1), []float64{10, 11}
	other.Ticker, other.Volatility = "XYZW3", nil
	return []market.AssetBar{first, other}, f.err
}
func (f *fakeMarket) Asset(context.Context, string) (appmarket.AssetDetail, error) {
	return appmarket.AssetDetail{AssetBar: sampleAsset(), Quote: &market.DelayedQuote{Price: 11, FetchedAt: time.Now()}}, f.err
}
func (f *fakeMarket) Bars(_ context.Context, _ string, to time.Time, limit int, interval chart.Interval, adjusted bool) ([]market.AssetBar, error) {
	f.to, f.limit, f.interval, f.adjusted = to, limit, interval, adjusted
	return []market.AssetBar{sampleAsset()}, f.err
}
func (f *fakeMarket) Chain(_ context.Context, _ string, expiry time.Time) (appmarket.Chain, error) {
	f.expiry = expiry
	unvalued := sampleOption()
	unvalued.Valuation, unvalued.Bid = nil, nil
	return appmarket.Chain{Asset: sampleAsset(), Expiries: []time.Time{january}, Expiry: january, Options: []market.OptionQuote{sampleOption(), unvalued}}, f.err
}
func (f *fakeMarket) Option(_ context.Context, _ string, expiry time.Time) (market.OptionQuote, error) {
	f.expiry = expiry
	return sampleOption(), f.err
}

type fakeGamma struct{ *fakeMarket }

func (f fakeGamma) Execute(context.Context, string) (appmarket.GammaReading, error) {
	return appmarket.GammaReading{Ticker: "ABCD3", Date: friday, Spot: 11,
		Gamma: &market.Gamma{CallWall: 12, PutWall: 10, Flip: new(10.6), MaxPain: 11, MaxPainExpiry: january, Net: -300, Containment: false}}, f.err
}

type fakeAnalyse struct{ *fakeMarket }

var zone = chart.Zone{Low: 9, High: 9.1, Strength: 2, Touches: []time.Time{friday, january}}

func (f fakeAnalyse) Execute(_ context.Context, _ string, to time.Time) (appmarket.Analysis, error) {
	f.to = to
	return appmarket.Analysis{Ticker: "ABCD3", Date: friday, Close: 11, Sessions: 250, Volatility: new(0.3),
		VolatilityRank: &pricing.VolatilityRank{Value: 0.5, Sessions: 252}, Calendar: calendar.ContextOf(friday),
		Chart: &chart.Analysis{Regime: chart.Uptrend, Score: 0.8, Checks: []chart.Check{{Name: "strong_trend", Supports: true}},
			Indicators: chart.Indicators{RSI: new(60.0), MACD: new(0.4)}, Candle: chart.MorningStar,
			Readings: chart.Readings{SMA20: chart.Above, RSI: chart.RSIBullish, MACD: chart.MACDCrossedUp}, Support: 9, Resistance: 12,
			Ranges:   []chart.Extremes{{Sessions: 20, Low: 9, High: 12}, {Sessions: 50, Low: 8.5, High: 12}},
			Pivots:   []chart.Pivot{{Index: 3, Date: friday, Price: 12, Kind: chart.SwingHigh}},
			Patterns: []chart.Pattern{{Index: 3, Date: friday, Candle: chart.Hammer}},
			Setups: []chart.Setup{{Name: chart.BollingerReentry, Direction: chart.Bullish, Date: friday},
				{Name: chart.RSIEarlyBreakout, Direction: chart.Bullish, Date: friday, Level: new(12.5), Status: chart.SetupPending,
					Line: &chart.Line{From: chart.Point{Date: friday.AddDate(0, 0, -20), Price: 70}, To: chart.Point{Date: friday, Price: 55.5}}}},
			Trend:    &chart.Line{From: chart.Point{Date: friday, Price: 10}, To: chart.Point{Date: friday, Price: 11}},
			Decision: chart.Decision{Action: chart.Enter, Direction: chart.Bullish, Reason: chart.AboveAverage, Trigger: new(9.0), Held: 50}},
		Horizons: []chart.HorizonAnalysis{{Horizon: chart.Long, Trend: chart.TrendDown, Average: chart.SMA40W, AverageValue: 10.5,
			Pivots:  []chart.Pivot{{Date: friday, Price: 9, Kind: chart.SwingLow}},
			Zones:   []chart.Zone{zone},
			Support: &zone, Patterns: []chart.Pattern{{Date: friday, Candle: chart.Hammer}},
			Figure: &chart.Figure{Kind: chart.Rectangle, Points: []chart.Point{{Date: friday, Price: 12}},
				Line:      chart.Line{From: chart.Point{Date: friday, Price: 12}, To: chart.Point{Date: friday, Price: 12}},
				Other:     &chart.Line{From: chart.Point{Date: friday, Price: 9}, To: chart.Point{Date: friday, Price: 9}},
				Direction: chart.Bullish, Broken: true, Target: new(15.0)}}},
		Agreement: &chart.Agreement{Kind: chart.Pullback, Direction: chart.TrendUp, Shared: []chart.SharedLevel{{Price: 9.05, Horizons: []chart.Horizon{chart.Short, chart.Long}}}},
		Watch: &chart.Watch{Confirm: 9.3, Target: 9.8, Stop: new(8.9), RewardRisk: new(1.5), Pace: 2, RSI: 56, VolumeRatio: new(1.2),
			Turns:   []chart.Turn{{Horizon: chart.Medium, Price: 9.4}},
			History: &chart.History{Episodes: 4, Target: 2, Stop: 1, ToTarget: new(6), ToStop: new(3)}}}, f.err
}

type fakeJobs struct {
	err     error
	request appjobs.RequestRunInput
	before  uuid.NullUUID
	limit   int
}

func sampleRun() jobs.Run {
	run := jobs.NewRun(jobs.Rates, friday, jobs.ByHand, "urn:b3lab:user:x", time.Now())
	run.Attempts = jobs.MaxAttempts
	run.Fail("cause", time.Now())
	return run
}

func (f *fakeJobs) Jobs(context.Context) ([]appjobs.JobState, error) {
	run := sampleRun()
	return []appjobs.JobState{{Definition: jobs.Definitions()[0], LastRun: &run}, {Definition: jobs.Definitions()[1]}}, f.err
}
func (f *fakeJobs) Runs(_ context.Context, _ jobs.Name, before uuid.NullUUID, limit int) ([]jobs.Run, error) {
	f.before, f.limit = before, limit
	return []jobs.Run{sampleRun(), sampleRun()}, f.err
}

type fakeRequestRun struct{ *fakeJobs }

func (f fakeRequestRun) Execute(_ context.Context, in appjobs.RequestRunInput) (uuid.UUID, error) {
	f.request = in
	return uuid.New(), f.err
}

func (f *fakeMarket) Intraday(_ context.Context, _ string, to time.Time, sessions, minutes int) ([]market.IntradayBar, error) {
	f.to, f.limit, f.minutes = to, sessions, minutes
	return []market.IntradayBar{{Start: calendar.At(friday, 605), Open: 10, High: 12, Low: 9, Close: 11, Trades: 5, Quantity: 100, Volume: 1050},
		{Start: calendar.At(calendar.Date(2026, 12, 21), 600), Open: 11, High: 11, Low: 11, Close: 11, Provisional: true}}, f.err
}

func TestMarketResponsesMatchTheContract(t *testing.T) {
	v, errs := validator.NewValidator(contract(t))
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	for _, path := range []string{"/assets", "/assets?sort=turnover", "/assets/ABCD3", "/assets/ABCD3/bars", "/assets/ABCD3/bars?interval=month", "/assets/ABCD3/bars?interval=5m", "/assets/ABCD3/analysis", "/assets/ABCD3/gamma", "/assets/ABCD3/options",
		"/options/ABCDA110?expiry=2027-01-15", "/calendar/2026-12-18"} {
		for name, tt := range map[string]struct {
			err    error
			login  bool
			status int
		}{
			"found":     {nil, true, 200},
			"anonymous": {nil, false, 401},
			"missing":   {market.ErrAssetNotFound, true, 404},
			"failure":   {errors.New("secret cause"), true, 500},
		} {
			if tt.err != nil && strings.HasPrefix(path, "/calendar") {
				continue
			}
			t.Run(path+" "+name, func(t *testing.T) {
				f := newFakes()
				f.market.err = tt.err
				r := jsonRequest("GET", "/api/v1"+path, "")
				if tt.login {
					withSession(r)
				}
				w := httptest.NewRecorder()
				f.api(t).ServeHTTP(w, r)
				if w.Code != tt.status || strings.Contains(w.Body.String(), "secret") {
					t.Fatalf("got %d %s, want %d", w.Code, w.Body, tt.status)
				}
				if ok, problems := v.ValidateHttpResponse(r, w.Result()); !ok {
					for _, p := range problems {
						t.Errorf("%s: %s %s", p.Message, p.Reason, w.Body)
					}
				}
			})
		}
	}
}

func TestMarketParameters(t *testing.T) {
	for _, path := range []string{"/assets?limit=101", "/assets?kind=x", "/assets?cursor=abc",
		"/assets?sort=nope", "/assets?sort=turnover&cursor=ABCD3", "/assets?sort=gain&cursor=turnover:5", "/assets?cursor=turnover:5",
		"/assets?sort=loss&cursor=loss:-1", "/assets?sort=loss&cursor=loss:9999999", "/assets?search=" + strings.Repeat("x", 51), "/assets/petr4", "/assets/ABCD3/bars?limit=1301", "/assets/ABCD3/bars?interval=hour", "/assets/ABCD3/bars?interval=7m",
		"/assets/ABCD3/bars?to=x", "/assets/ABCD3/analysis?to=2026-13-01", "/assets/ABCD3/options?expiry=x", "/options/ABCDA110", "/options/a%27b?expiry=2027-01-15",
		"/calendar/x", "/calendar/0001-01-01"} {
		w := httptest.NewRecorder()
		newFakes().api(t).ServeHTTP(w, withSession(jsonRequest("GET", "/api/v1"+path, "")))
		if w.Code != 400 || !strings.Contains(w.Body.String(), "INVALID_PARAMETER") {
			t.Errorf("%s: %d %s", path, w.Code, w.Body)
		}
	}
	f := newFakes()
	get := func(path string) string {
		w := httptest.NewRecorder()
		f.api(t).ServeHTTP(w, withSession(jsonRequest("GET", "/api/v1"+path, "")))
		return w.Body.String()
	}
	if body := get("/assets?search=ab&kind=stock&cursor=ABCD3&limit=1"); f.market.filter != (market.AssetFilter{Search: "ab", Kind: market.Stock, Order: market.ByTicker, After: "ABCD3", Limit: 2}) ||
		!strings.Contains(body, `"next_cursor":"ABCD3"`) || strings.Contains(body, "XYZW3") {
		t.Errorf("filter = %+v, body = %s", f.market.filter, body)
	}
	body := get("/assets?sort=turnover&cursor=turnover:50&limit=1")
	if f.market.filter != (market.AssetFilter{Order: market.ByTurnover, Offset: 50, Limit: 2}) || !strings.Contains(body, `"next_cursor":"turnover:51"`) {
		t.Errorf("filter = %+v, body = %s", f.market.filter, body)
	}
	if !strings.Contains(body, `"change":0.1,"closes":[10,11]`) {
		t.Errorf("assets without change and closes: %s", body)
	}
	get("/assets/ABCD3/bars?to=2026-12-18&limit=3")
	if !f.market.to.Equal(friday) || f.market.limit != 3 || f.market.interval != chart.Daily || !f.market.adjusted {
		t.Errorf("to = %v, limit = %d, interval = %q", f.market.to, f.market.limit, f.market.interval)
	}
	get("/assets/ABCD3/bars?interval=week&adjusted=false")
	if f.market.interval != chart.Weekly || f.market.adjusted {
		t.Errorf("interval = %q", f.market.interval)
	}
	body = get("/assets/ABCD3/bars?to=2026-12-18&interval=120m&limit=7")
	if f.market.minutes != 120 || f.market.limit != 7 || !f.market.to.Equal(friday) ||
		!strings.Contains(body, `{"date":"2026-12-18","time":"2026-12-18T10:05:00-03:00","open":10,"high":12,"low":9,"close":11,"average":10.5,`) ||
		!strings.Contains(body, `"volume":1050},{"date":"2026-12-21"`) || !strings.Contains(body, `"volume":0,"provisional":true}`) {
		t.Errorf("minutes = %d, limit = %d, body = %s", f.market.minutes, f.market.limit, body)
	}
	body = get("/assets/ABCD3/analysis")
	for _, want := range []string{`"indicators":{"rsi":60,"macd":0.4},"readings":{"sma20":"above","rsi":"bullish","macd":"crossed_up"},"candle":"morning_star"`,
		`"ranges":[{"sessions":20,"low":9,"high":12},{"sessions":50,"low":8.5,"high":12}]`,
		`"pivots":[{"date":"2026-12-18","price":12,"kind":"high"}]`, `"patterns":[{"date":"2026-12-18","candle":"hammer"}]`,
		`"trend":{"from":{"date":"2026-12-18","price":10},"to":{"date":"2026-12-18","price":11}}`,
		`"setups":[{"name":"bollinger_reentry","direction":"bullish","date":"2026-12-18"},{"name":"rsi_early_breakout","direction":"bullish",` +
			`"date":"2026-12-18","level":12.5,"status":"pending","rsi_line":{"from":{"date":"2026-11-28","value":70},"to":{"date":"2026-12-18","value":55.5}}}]`,
		`"decision":{"action":"enter","direction":"bullish","reason":"above_average","trigger":9,"held":50,"against":["long"]}`,
		`"horizons":[{"horizon":"long","interval":"week","trend":"down","average":{"name":"sma40w","value":10.5},"pivots":[{"date":"2026-12-18","price":9,"kind":"low"}],` +
			`"zones":[{"low":9,"high":9.1,"strength":2,"touches":["2026-12-18","2027-01-15"]}],"support":{"low":9,"high":9.1,"strength":2,"touches":["2026-12-18","2027-01-15"]},` +
			`"patterns":[{"date":"2026-12-18","candle":"hammer"}],` +
			`"figure":{"kind":"rectangle","points":[{"date":"2026-12-18","price":12}],"line":{"from":{"date":"2026-12-18","price":12},"to":{"date":"2026-12-18","price":12}},` +
			`"other":{"from":{"date":"2026-12-18","price":9},"to":{"date":"2026-12-18","price":9}},"direction":"bullish","broken":true,"target":15}}]`,
		`"agreement":{"kind":"pullback","direction":"up","shared":[{"price":9.05,"horizons":["short","long"]}]}`} {
		if !strings.Contains(body, want) {
			t.Errorf("analysis without %s: %s", want, body)
		}
	}
	body = get("/assets/ABCD3/options?expiry=2027-01-15")
	if !f.market.expiry.Equal(january) {
		t.Errorf("expiry = %v", f.market.expiry)
	}
	if !strings.Contains(body, `"open_interest":400,"reference_premium":1.05,"reference_volatility":0.31`) {
		t.Errorf("options without the data of B3: %s", body)
	}
}

func TestJobRoutes(t *testing.T) {
	v, errs := validator.NewValidator(contract(t))
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	const runs = "/api/v1/admin/jobs/rates/runs"
	for name, tt := range map[string]struct {
		user               *fakes
		method, path, body string
		err                error
		status             int
	}{
		"list":         {platformAdmin(), "GET", "/api/v1/admin/jobs", "", nil, 200},
		"list owner":   {newFakes(), "GET", "/api/v1/admin/jobs", "", nil, 403},
		"runs":         {platformAdmin(), "GET", runs + "?limit=1&cursor=" + adminID, "", nil, 200},
		"bad cursor":   {platformAdmin(), "GET", runs + "?cursor=x", "", nil, 400},
		"runs unknown": {platformAdmin(), "GET", runs, "", jobs.ErrUnknownJob, 404},
		"run":          {platformAdmin(), "POST", runs, `{"date":"2026-12-18"}`, nil, 202},
		"run today":    {platformAdmin(), "POST", runs, `{}`, nil, 202},
		"run owner":    {newFakes(), "POST", runs, `{}`, nil, 403},
		"bad date":     {platformAdmin(), "POST", runs, `{"date":"x"}`, nil, 400},
		"wrong date":   {platformAdmin(), "POST", runs, `{}`, jobs.ErrInvalidDate, 400},
		"queued":       {platformAdmin(), "POST", runs, `{}`, jobs.ErrAlreadyQueued, 409},
	} {
		t.Run(name, func(t *testing.T) {
			f := &adminFakes{}
			f.jobs.err = tt.err
			r := withSession(jsonRequest(tt.method, tt.path, tt.body))
			w := httptest.NewRecorder()
			adminRouter(t, tt.user, f).ServeHTTP(w, r)
			if w.Code != tt.status {
				t.Fatalf("got %d %s, want %d", w.Code, w.Body, tt.status)
			}
			if ok, problems := v.ValidateHttpResponse(r, w.Result()); !ok {
				for _, p := range problems {
					t.Errorf("%s: %s %s", p.Message, p.Reason, w.Body)
				}
			}
			switch name {
			case "run":
				if f.jobs.request.Job != jobs.Rates || !f.jobs.request.Date.Equal(friday) || f.jobs.request.Origin.ActorURI == "" {
					t.Errorf("request = %+v", f.jobs.request)
				}
			case "runs":
				if f.jobs.limit != 2 || f.jobs.before.UUID.String() != adminID || !strings.Contains(w.Body.String(), "next_cursor") {
					t.Errorf("limit = %d, before = %v, body = %s", f.jobs.limit, f.jobs.before, w.Body)
				}
			}
		})
	}
}
