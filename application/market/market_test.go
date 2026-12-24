package market_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	app "github.com/adirkuhn/b3core/application/market"
	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/domain/jobs"
	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/pricing"
	"github.com/adirkuhn/b3core/domain/settings"
)

var (
	friday  = calendar.Date(2026, 12, 18)
	january = calendar.Date(2027, 1, 15)
	origin  = events.Origin{ActorURI: "urn:b3lab:system", CorrelationID: uuid.New()}
)

// stored implements settings.Repository with fixed values.
type stored struct {
	settings.Repository
	values map[string]string
}

func (s stored) All(context.Context) (map[string]string, error) { return s.values, nil }

// world implements the other ports in memory.
type world struct {
	jobs.Repository

	day       market.Day
	rates     []market.Rate
	sourceErr error
	periods   [][2]time.Time

	savedDay    *market.Day
	savedRates  int
	savedQuotes []market.DelayedQuote
	noRate      bool
	sessions    []time.Time
	planned     []jobs.Run
	events      []string
	inTx        bool

	references      []market.OptionReference
	savedReferences []market.OptionReference
	fileSessions    map[market.ReferenceFile][]time.Time

	intraday      []market.IntradayDay
	savedIntraday []market.IntradayDay
	complete      bool

	todayErr   error
	todayAsked []string
	savedToday []market.IntradayDay

	years     map[int][]market.Day
	savedDays []market.Day
	succeeded []time.Time
}

func (w *world) WithTenant(ctx context.Context, id uuid.UUID, fn func(context.Context) error) error {
	if id != settings.SystemTenant {
		return errors.New("market data belongs to the system tenant")
	}
	w.inTx = true
	defer func() { w.inTx = false }()
	return fn(ctx)
}
func (w *world) Now() time.Time { return time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC) }
func (w *world) Record(_ context.Context, e events.Event) error {
	w.events = append(w.events, e.Type)
	return nil
}
func (w *world) noTx() error {
	if w.inTx {
		return errors.New("a download must not hold a transaction open")
	}
	return w.sourceErr
}
func (w *world) Daily(context.Context, time.Time) (market.Day, error) { return w.day, w.noTx() }
func (w *world) Rates(_ context.Context, from, to time.Time) ([]market.Rate, error) {
	w.periods = append(w.periods, [2]time.Time{from, to})
	return w.rates, w.noTx()
}
func (w *world) Quote(_ context.Context, ticker string) (market.DelayedQuote, error) {
	if ticker == "NONE3" {
		return market.DelayedQuote{}, market.ErrNotPublished
	}
	return market.DelayedQuote{Ticker: ticker, Price: 1}, w.noTx()
}
func (w *world) Today(_ context.Context, ticker string) ([]market.MinutePrice, error) {
	w.todayAsked = append(w.todayAsked, ticker)
	if ticker == "XYZW4" {
		return nil, market.ErrNotPublished
	}
	if w.todayErr != nil {
		return nil, w.todayErr
	}
	return []market.MinutePrice{{At: calendar.At(friday, 603), Price: 1}}, w.noTx()
}
func (w *world) SaveProvisional(_ context.Context, days []market.IntradayDay) error {
	if !w.inTx {
		return errors.New("candles must be saved in a transaction")
	}
	w.savedToday = days
	return nil
}
func (w *world) SaveDay(_ context.Context, day market.Day) error {
	if !w.inTx {
		return errors.New("saved outside a transaction")
	}
	w.savedDay = &day
	w.savedDays = append(w.savedDays, day)
	return nil
}
func (w *world) Year(_ context.Context, year int, each func(market.Day) error) error {
	if err := w.noTx(); err != nil {
		return err
	}
	days, ok := w.years[year]
	if !ok {
		return market.ErrNotPublished
	}
	for _, day := range days {
		if err := each(day); err != nil {
			return err
		}
	}
	return nil
}
func (w *world) Done(_ context.Context, job jobs.Name, _ time.Time) ([]time.Time, error) {
	if job != jobs.YearlyPrices {
		return nil, errors.New("asked for " + string(job))
	}
	return w.succeeded, nil
}
func (w *world) SaveRates(_ context.Context, rates []market.Rate) error {
	w.savedRates += len(rates)
	return nil
}
func (w *world) SaveQuotes(_ context.Context, q []market.DelayedQuote) error {
	w.savedQuotes = q
	return nil
}
func (w *world) RateOn(_ context.Context, date time.Time) (market.Rate, error) {
	if w.noRate {
		return market.Rate{}, market.ErrNoRate
	}
	return market.Rate{Date: date, Selic: 0.1365}, nil
}
func (w *world) SessionsSince(context.Context, time.Time) ([]time.Time, error) {
	return w.sessions, nil
}
func (w *world) Add(_ context.Context, run jobs.Run) (bool, error) {
	w.planned = append(w.planned, run)
	return run.ReferenceDate != friday, nil
}

func (w *world) OptionReferences(_ context.Context, file market.ReferenceFile, _ time.Time) ([]market.OptionReference, int, error) {
	if file != market.PremiumFile {
		return nil, 0, errors.New("asked for " + string(file))
	}
	return w.references, 2, w.noTx()
}
func (w *world) SaveReferences(_ context.Context, file market.ReferenceFile, _ time.Time, refs []market.OptionReference, versions int) (int, error) {
	if !w.inTx || versions != 2 {
		return 0, errors.New("references must be saved in a transaction with their versions")
	}
	w.savedReferences = refs
	return len(refs) - 1, nil // one option is unknown
}
func (w *world) FileSessionsSince(_ context.Context, file market.ReferenceFile, _ time.Time) ([]time.Time, error) {
	return w.fileSessions[file], nil
}

func (w *world) AssetsOn(context.Context, time.Time) ([]market.AssetBar, error) {
	return w.day.Assets, nil
}
func (w *world) Intraday(context.Context, time.Time, []string) ([]market.IntradayDay, error) {
	return w.intraday, w.noTx()
}
func (w *world) SaveIntraday(_ context.Context, _ time.Time, days []market.IntradayDay, complete bool) error {
	if !w.inTx {
		return errors.New("candles must be saved in a transaction")
	}
	w.savedIntraday, w.complete = days, complete
	return nil
}

func (w *world) store() app.Store { return app.Store{Transactor: w, Writer: w, Recorder: w, Clock: w} }

func TestImportDailyPrices(t *testing.T) {
	model := pricing.Option{Kind: pricing.Call, Spot: 40, Strike: 40, Years: 13.0 / 252, Rate: pricing.ContinuousRate(0.1365)}
	w := &world{day: market.Day{Date: friday,
		Assets:  []market.AssetBar{{Asset: market.Asset{Ticker: "ABCD3", ISIN: "X"}, Bar: chart.Bar{Close: 40}}},
		Options: []market.OptionQuote{{Ticker: "ABCDA400", UnderlyingISIN: "X", Expiry: january, Kind: pricing.Call, Strike: 40, Close: model.Price(0.3)}}}}
	uc := app.NewImportDailyPrices(w, stored{}, w.store())
	n, err := uc.Execute(t.Context(), app.ImportInput{Date: friday, Origin: origin})
	if err != nil || n != 2 || w.savedDay == nil || w.savedDay.Options[0].Valuation == nil || !slices.Equal(w.events, []string{"market.daily_prices.imported"}) {
		t.Errorf("n = %d, %v, world = %+v", n, err, w)
	}
	for _, broken := range []*world{{noRate: true, day: session(friday)}, {sourceErr: market.ErrNotPublished}} {
		if _, err := app.NewImportDailyPrices(broken, stored{}, broken.store()).Execute(t.Context(), app.ImportInput{Date: friday, Origin: origin}); err == nil || broken.savedDay != nil || broken.events != nil {
			t.Errorf("error = %v, world = %+v", err, broken)
		}
	}
}

func TestImportRates(t *testing.T) {
	w := &world{rates: []market.Rate{{Date: friday, Selic: 0.1365}}}
	n, err := app.NewImportRates(w, w.store()).Execute(t.Context(), app.ImportInput{Date: friday, Origin: origin})
	if err != nil || n != 1 || w.savedRates != 1 || !slices.Equal(w.events, []string{"market.rates.imported"}) ||
		w.periods[0] != [2]time.Time{friday.AddDate(0, 0, -30), friday} {
		t.Errorf("n = %d, %v, world = %+v", n, err, w)
	}
	none := &world{}
	if n, err := app.NewImportRates(none, none.store()).Execute(t.Context(), app.ImportInput{Date: friday, Origin: origin}); n != 0 || err != nil || none.events != nil {
		t.Errorf("no rates: %d, %v, %v", n, err, none.events)
	}
}

func TestUpdateQuotes(t *testing.T) {
	w := &world{}
	tickers := stored{values: map[string]string{settings.QuotesTickers: "ABCD3,NONE3,XYZW4"}}
	n, err := app.NewUpdateQuotes(w, tickers, w.store(), nil, time.Millisecond).Execute(t.Context(), app.ImportInput{Date: friday, Origin: origin})
	if err != nil || n != 2 || len(w.savedQuotes) != 2 || !slices.Equal(w.events, []string{"market.delayed_quotes.updated"}) {
		t.Errorf("n = %d, %v, world = %+v", n, err, w)
	}
	if len(w.savedToday) != 1 || w.savedToday[0].Ticker != "ABCD3" || len(w.savedToday[0].Bars) != 1 || !w.savedToday[0].Bars[0].Provisional {
		t.Errorf("today = %+v", w.savedToday)
	}
	// Quotes that are due without tickers are a mistake of the settings, not
	// a success with no records.
	none := &world{}
	n, err = app.NewUpdateQuotes(none, stored{}, none.store(), noOptions{}, 0).Execute(t.Context(), app.ImportInput{Date: friday, Origin: origin})
	if n != 0 || !errors.Is(err, jobs.ErrMisconfigured) || !strings.Contains(err.Error(), settings.QuotesTickers) || none.events != nil {
		t.Errorf("no tickers: %d, %v", n, err)
	}
}

// The prices of today are an extra, so their failure must not cost the quotes,
// and a source that is down is not asked again for every asset.
func TestUpdateQuotesSurvivesWithoutThePricesOfToday(t *testing.T) {
	w := &world{todayErr: errors.New("status 500")}
	tickers := stored{values: map[string]string{settings.QuotesTickers: "ABCD3,ABCD4,ABCD5,ABCD6,ABCD7"}}
	n, err := app.NewUpdateQuotes(w, tickers, w.store(), nil, 0).Execute(t.Context(), app.ImportInput{Date: friday, Origin: origin})
	if err != nil || n != 5 || len(w.savedQuotes) != 5 || w.savedToday != nil || len(w.todayAsked) != 3 {
		t.Errorf("n = %d, %v, asked %v, saved %v", n, err, w.todayAsked, w.savedToday)
	}
}

type noOptions struct{}

func (noOptions) WatchedOptions(context.Context, int) ([]string, error) { return nil, nil }

type options []string

func (o options) WatchedOptions(ctx context.Context, most int) ([]string, error) {
	if most != app.MaxWatchedOptions {
		return nil, errors.New("asked for too many")
	}
	return o, nil
}

// The options of the followed entries are quoted too, without the prices
// of today, which only shares have.
func TestUpdateQuotesPricesTheFollowedOptions(t *testing.T) {
	w := &world{}
	tickers := stored{values: map[string]string{settings.QuotesTickers: "ABCD3"}}
	n, err := app.NewUpdateQuotes(w, tickers, w.store(), options{"ABCDA400", "ABCD3"}, 0).Execute(t.Context(), app.ImportInput{Date: friday, Origin: origin})
	if err != nil || n != 2 || len(w.savedQuotes) != 2 || !slices.Equal(w.todayAsked, []string{"ABCD3"}) {
		t.Errorf("n = %d, %v, today %v", n, err, w.todayAsked)
	}
	// Followed options alone are enough to run.
	none := &world{}
	if n, err := app.NewUpdateQuotes(none, stored{}, none.store(), options{"ABCDA400"}, 0).Execute(t.Context(), app.ImportInput{Date: friday, Origin: origin}); n != 1 || err != nil {
		t.Errorf("options alone: %d, %v", n, err)
	}
}

func TestImportHistoryPlansMissingSessions(t *testing.T) {
	wednesday := calendar.Date(2026, 12, 16)
	w := &world{rates: []market.Rate{{Date: friday, Selic: 0.1365}}, sessions: []time.Time{calendar.Date(2026, 12, 17)}, fileSessions: complete()}
	n, err := app.NewImportHistory(app.NewImportRates(w, w.store()), w, stored{}, w.store()).Execute(t.Context(), app.ImportInput{Date: wednesday, Origin: origin})
	if err != nil {
		t.Fatal(err)
	}
	var dates []string
	for _, run := range w.planned {
		dates = append(dates, run.ReferenceDate.Format(time.DateOnly))
		if run.Job != jobs.DailyPrices || run.Trigger != jobs.ByHistory {
			t.Errorf("planned %+v", run)
		}
	}
	// Thursday is imported, the weekend has no session and Tuesday is today.
	// Friday was already waiting, so it does not count.
	if !slices.Equal(dates, []string{"2026-12-16", "2026-12-18", "2026-12-21"}) || n != 2 {
		t.Errorf("planned %v, counted %d", dates, n)
	}
	if w.periods[0] != [2]time.Time{wednesday.AddDate(0, 0, -30), calendar.Date(2026, 12, 22)} {
		t.Errorf("rates of %v", w.periods)
	}
}

func TestImportHistoryLoadsRatesFromTheFirstMissingSession(t *testing.T) {
	monday, wednesday := calendar.Date(2026, 12, 14), calendar.Date(2026, 12, 16)
	w := &world{rates: []market.Rate{{Date: friday, Selic: 0.1365}},
		sessions: []time.Time{monday, calendar.Date(2026, 12, 15), calendar.Date(2026, 12, 17)}, fileSessions: complete()}
	if _, err := app.NewImportHistory(app.NewImportRates(w, w.store()), w, stored{}, w.store()).Execute(t.Context(),
		app.ImportInput{Date: monday, Origin: origin}); err != nil {
		t.Fatal(err)
	}
	if len(w.periods) != 1 || w.periods[0] != [2]time.Time{wednesday.AddDate(0, 0, -30), calendar.Date(2026, 12, 22)} {
		t.Errorf("rates of %v", w.periods)
	}
}

// The schedule runs the history every session, so a complete history must
// cost nothing.
func TestImportHistoryWithNothingMissingDownloadsNothing(t *testing.T) {
	var all []time.Time
	for d := calendar.Date(2026, 12, 14); d.Before(calendar.Date(2026, 12, 22)); d = d.AddDate(0, 0, 1) {
		if calendar.IsSession(d) {
			all = append(all, d)
		}
	}
	w := &world{rates: []market.Rate{{Date: friday, Selic: 0.1365}}, sessions: all,
		fileSessions: map[market.ReferenceFile][]time.Time{market.PremiumFile: all, market.PriceReport: all, market.TradeFile: all}}
	n, err := app.NewImportHistory(app.NewImportRates(w, w.store()), w, stored{}, w.store()).Execute(t.Context(),
		app.ImportInput{Date: all[0], Origin: origin})
	if err != nil || n != 0 || len(w.periods) != 0 || len(w.planned) != 0 || len(w.events) != 0 {
		t.Errorf("n = %d, err = %v, rates of %v, planned %v, events %v", n, err, w.periods, w.planned, w.events)
	}
}

// complete has every session of December 2026 for both files.
func complete() map[market.ReferenceFile][]time.Time {
	var all []time.Time
	for d := calendar.Date(2026, 12, 1); d.Before(calendar.Date(2027, 1, 1)); d = d.AddDate(0, 0, 1) {
		all = append(all, d)
	}
	return map[market.ReferenceFile][]time.Time{market.PremiumFile: all, market.PriceReport: all, market.TradeFile: all}
}

func TestImportOptionReferences(t *testing.T) {
	w := &world{references: []market.OptionReference{{Ticker: "ABCDA400"}, {Ticker: "NEWWA100"}}}
	n, err := app.NewImportOptionReferences(market.PremiumFile, w, w.store()).Execute(t.Context(), app.ImportInput{Date: friday, Origin: origin})
	if err != nil || n != 1 || len(w.savedReferences) != 2 {
		t.Fatalf("n = %d, err = %v, saved %v", n, err, w.savedReferences)
	}
	if !slices.Equal(w.events, []string{"market.b3_file.imported"}) {
		t.Errorf("events = %v", w.events)
	}
	w.sourceErr = market.ErrNotPublished
	if _, err := app.NewImportOptionReferences(market.PremiumFile, w, w.store()).Execute(t.Context(),
		app.ImportInput{Date: friday, Origin: origin}); !errors.Is(err, market.ErrNotPublished) {
		t.Errorf("not published: %v", err)
	}
}

func TestImportHistoryPlansMissingFiles(t *testing.T) {
	monday := calendar.Date(2026, 12, 14)
	all := []time.Time{monday, calendar.Date(2026, 12, 15), calendar.Date(2026, 12, 16), calendar.Date(2026, 12, 17), friday, calendar.Date(2026, 12, 21)}
	w := &world{rates: []market.Rate{{Date: friday, Selic: 0.1365}}, sessions: all,
		fileSessions: map[market.ReferenceFile][]time.Time{market.PremiumFile: all[1:], market.PriceReport: all, market.TradeFile: all}}
	if _, err := app.NewImportHistory(app.NewImportRates(w, w.store()), w, stored{}, w.store()).Execute(t.Context(),
		app.ImportInput{Date: monday, Origin: origin}); err != nil {
		t.Fatal(err)
	}
	if len(w.planned) != 1 || w.planned[0].Job != jobs.B3Premiums || !w.planned[0].ReferenceDate.Equal(monday) || w.planned[0].Trigger != jobs.ByHistory {
		t.Errorf("planned %+v", w.planned)
	}
}

func TestAnalyse(t *testing.T) {
	bars := make([]market.AssetBar, 120)
	for i := range bars {
		price := 100 + float64(i)
		bars[i] = market.AssetBar{Asset: market.Asset{Ticker: "ABCD3"}, Volatility: new(0.2 + float64(i)/1000),
			Bar: chart.Bar{Date: friday.AddDate(0, 0, i-119), Open: price, High: price + 1, Low: price - 1, Close: price}}
	}
	got := app.Analyse(bars, chart.DefaultThresholds)
	if got.Ticker != "ABCD3" || !got.Date.Equal(friday) || got.Sessions != 120 || got.Chart == nil || got.Chart.Regime != chart.Uptrend ||
		got.VolatilityRank == nil || got.VolatilityRank.Value != 1 || got.Calendar.SessionsToExpiry != 0 {
		t.Errorf("got %+v", got)
	}
	for i := range bars[110:] {
		bars[110+i].Distribution = 1
	}
	horizons, agreement := app.ReadHorizons(bars)
	if len(horizons) != 2 || horizons[1].Horizon != chart.Medium || horizons[1].Trend != chart.TrendUp ||
		agreement == nil || agreement.Kind != chart.Aligned {
		t.Errorf("horizons %+v, agreement %+v", horizons, agreement)
	}
	// A corporate action of no usual ratio ends the history, and no options today.
	bars[110].Open, bars[119].Volatility = 150, nil
	if got := app.Analyse(bars, chart.DefaultThresholds); got.Chart != nil || got.Sessions > 10 || got.VolatilityRank != nil {
		t.Errorf("after an odd gap: %+v", got)
	}
	if horizons, agreement := app.ReadHorizons(bars); len(horizons) != 0 || agreement != nil {
		t.Errorf("horizons after an odd gap: %+v", horizons)
	}
}
