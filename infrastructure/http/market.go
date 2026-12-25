package httpapi

import (
	"fmt"
	"math"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	appmarket "github.com/adirkuhn/b3core/application/market"
	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/strategy"
)

const (
	defaultBars   = 252
	maxBars       = 1300
	maxSearch     = 50
	quoteDelay    = 15
	earliestYear  = 1986 // B3 publishes prices since then
	farthestYears = 20
)

var tickerPattern = regexp.MustCompile(`^[A-Z0-9]{5,12}$`)

type barView struct {
	Date string `json:"date"`
	// Time is the start of an intraday candle.
	Time       *time.Time `json:"time,omitempty"`
	Open       float64    `json:"open"`
	High       float64    `json:"high"`
	Low        float64    `json:"low"`
	Close      float64    `json:"close"`
	Average    float64    `json:"average"`
	Trades     int        `json:"trades"`
	Quantity   int64      `json:"quantity"`
	Volume     float64    `json:"volume"`
	Volatility *float64   `json:"volatility,omitempty"`
	// Provisional marks the candles of today from delayed prices.
	Provisional bool `json:"provisional,omitempty"`
}

type assetView struct {
	Ticker  string  `json:"ticker"`
	URI     string  `json:"uri"`
	ISIN    string  `json:"isin"`
	Name    string  `json:"name"`
	Class   string  `json:"class"`
	Kind    string  `json:"kind"`
	LastBar barView `json:"last_bar"`
	// Only lists fill these.
	Change *float64  `json:"change,omitempty"`
	Closes []float64 `json:"closes,omitempty"`
}

type delayedQuoteView struct {
	Price        float64   `json:"price"`
	Open         float64   `json:"open"`
	High         float64   `json:"high"`
	Low          float64   `json:"low"`
	Change       float64   `json:"change"`
	DelayMinutes int       `json:"delay_minutes"`
	FetchedAt    time.Time `json:"fetched_at"`
}

type assetDetailView struct {
	Asset        assetView         `json:"asset"`
	DelayedQuote *delayedQuoteView `json:"delayed_quote,omitempty"`
}

type checkView struct {
	Name     string `json:"name"`
	Supports bool   `json:"supports"`
}

type indicatorsView struct {
	SMA20          *float64 `json:"sma20,omitempty"`
	SMA50          *float64 `json:"sma50,omitempty"`
	SMA200         *float64 `json:"sma200,omitempty"`
	RSI            *float64 `json:"rsi,omitempty"`
	ATR            *float64 `json:"atr,omitempty"`
	ADX            *float64 `json:"adx,omitempty"`
	PlusDI         *float64 `json:"plus_di,omitempty"`
	MinusDI        *float64 `json:"minus_di,omitempty"`
	BollingerUpper *float64 `json:"bollinger_upper,omitempty"`
	BollingerLower *float64 `json:"bollinger_lower,omitempty"`
	EMA9           *float64 `json:"ema9,omitempty"`
	EMA21          *float64 `json:"ema21,omitempty"`
	MACD           *float64 `json:"macd,omitempty"`
	MACDSignal     *float64 `json:"macd_signal,omitempty"`
	StochasticK    *float64 `json:"stochastic_k,omitempty"`
	StochasticD    *float64 `json:"stochastic_d,omitempty"`
	OBV            *float64 `json:"obv,omitempty"`
	Volume         *float64 `json:"volume,omitempty"`
	VolumeAverage  *float64 `json:"volume_average,omitempty"`
}

type readingsView struct {
	EMA9       string `json:"ema9,omitempty"`
	EMA21      string `json:"ema21,omitempty"`
	SMA20      string `json:"sma20,omitempty"`
	SMA50      string `json:"sma50,omitempty"`
	SMA200     string `json:"sma200,omitempty"`
	RSI        string `json:"rsi,omitempty"`
	Stochastic string `json:"stochastic,omitempty"`
	MACD       string `json:"macd,omitempty"`
	ADX        string `json:"adx,omitempty"`
	Bollinger  string `json:"bollinger,omitempty"`
	ATR        string `json:"atr,omitempty"`
	Volume     string `json:"volume,omitempty"`
	OBV        string `json:"obv,omitempty"`
}

func viewReadings(r chart.Readings) readingsView {
	return readingsView{EMA9: string(r.EMA9), EMA21: string(r.EMA21), SMA20: string(r.SMA20), SMA50: string(r.SMA50),
		SMA200: string(r.SMA200), RSI: string(r.RSI), Stochastic: string(r.Stochastic), MACD: string(r.MACD),
		ADX: string(r.ADX), Bollinger: string(r.Bollinger), ATR: string(r.ATR), Volume: string(r.Volume), OBV: string(r.OBV)}
}

type chartView struct {
	Regime     string         `json:"regime"`
	Score      float64        `json:"score"`
	Checks     []checkView    `json:"checks"`
	Indicators indicatorsView `json:"indicators"`
	Readings   readingsView   `json:"readings"`
	Candle     string         `json:"candle,omitempty"`
	Support    float64        `json:"support"`
	Resistance float64        `json:"resistance"`
	Ranges     []rangeView    `json:"ranges"`
	Pivots     []pivotView    `json:"pivots"`
	Patterns   []patternView  `json:"patterns"`
	Setups     []setupView    `json:"setups"`
	Trend      *lineView      `json:"trend,omitempty"`
	Decision   decisionView   `json:"decision"`
}

type setupView struct {
	Name      string       `json:"name"`
	Direction string       `json:"direction"`
	Date      string       `json:"date"`
	Level     *float64     `json:"level,omitempty"`
	Status    string       `json:"status,omitempty"`
	RSILine   *rsiLineView `json:"rsi_line,omitempty"`
}

type rsiPointView struct {
	Date  string  `json:"date"`
	Value float64 `json:"value"`
}

type rsiLineView struct {
	From rsiPointView `json:"from"`
	To   rsiPointView `json:"to"`
}

// rsiValue keeps two decimals of an RSI.
func rsiValue(v float64) float64 { return math.Round(v*100) / 100 }

func viewSetup(s chart.Setup) setupView {
	v := setupView{Name: string(s.Name), Direction: string(s.Direction), Date: formatDate(s.Date), Level: s.Level, Status: string(s.Status)}
	if s.Line != nil {
		v.RSILine = &rsiLineView{From: rsiPointView{formatDate(s.Line.From.Date), rsiValue(s.Line.From.Price)},
			To: rsiPointView{formatDate(s.Line.To.Date), rsiValue(s.Line.To.Price)}}
	}
	return v
}

type rangeView struct {
	Sessions int     `json:"sessions"`
	Low      float64 `json:"low"`
	High     float64 `json:"high"`
}

type pivotView struct {
	Date  string  `json:"date"`
	Price float64 `json:"price"`
	Kind  string  `json:"kind"`
}

type patternView struct {
	Date   string `json:"date"`
	Candle string `json:"candle"`
}

type pointView struct {
	Date  string  `json:"date"`
	Price float64 `json:"price"`
}

type lineView struct {
	From pointView `json:"from"`
	To   pointView `json:"to"`
}

type decisionView struct {
	Action    string   `json:"action"`
	Direction string   `json:"direction,omitempty"`
	Reason    string   `json:"reason"`
	Trigger   *float64 `json:"trigger,omitempty"`
	Held      int      `json:"held,omitempty"`
	Against   []string `json:"against,omitempty"`
}

type rankView struct {
	Value      float64 `json:"value"`
	Percentile float64 `json:"percentile"`
	Sessions   int     `json:"sessions"`
}

// ivReadings name the brackets for people: options are cheap, fair or rich.
var ivReadings = map[strategy.Bracket]string{strategy.Low: "cheap", strategy.Middle: "fair", strategy.High: "rich",
	strategy.Unknown: "unknown"}

type calendarView struct {
	Date             string `json:"date"`
	Session          bool   `json:"session"`
	ISOWeek          int    `json:"iso_week"`
	WeekOfMonth      int    `json:"week_of_month"`
	SessionsToExpiry int    `json:"sessions_to_expiry"`
	SessionsToCopom  *int   `json:"sessions_to_copom,omitempty"`
	HolidayEve       bool   `json:"holiday_eve"`
	Carnival         bool   `json:"carnival"`
	YearEnd          bool   `json:"year_end"`
	BrazilElection   bool   `json:"brazil_election"`
	USElection       bool   `json:"us_election"`
	WorldCup         bool   `json:"world_cup"`
	Olympics         bool   `json:"olympics"`
}

type analysisView struct {
	Ticker         string         `json:"ticker"`
	Date           string         `json:"date"`
	Close          float64        `json:"close"`
	Sessions       int            `json:"sessions"`
	Chart          *chartView     `json:"chart,omitempty"`
	Volatility     *float64       `json:"volatility,omitempty"`
	VolatilityRank *rankView      `json:"volatility_rank,omitempty"`
	IVReading      string         `json:"iv_reading"`
	Calendar       calendarView   `json:"calendar"`
	Horizons       []horizonView  `json:"horizons"`
	Agreement      *agreementView `json:"agreement,omitempty"`
	Watch          *watchView     `json:"watch,omitempty"`
	Outdated       bool           `json:"outdated"`
}

type turnView struct {
	Horizon string  `json:"horizon"`
	Price   float64 `json:"price"`
}

type watchHistoryView struct {
	Episodes int  `json:"episodes"`
	Target   int  `json:"target"`
	Stop     int  `json:"stop"`
	ToTarget *int `json:"to_target,omitempty"`
	ToStop   *int `json:"to_stop,omitempty"`
}

type watchView struct {
	Confirm     float64           `json:"confirm"`
	Target      float64           `json:"target"`
	Projected   bool              `json:"projected"`
	Stop        *float64          `json:"stop,omitempty"`
	RewardRisk  *float64          `json:"reward_risk,omitempty"`
	Pace        int               `json:"pace"`
	Turns       []turnView        `json:"turns"`
	History     *watchHistoryView `json:"history,omitempty"`
	VolumeRatio *float64          `json:"volume_ratio,omitempty"`
	RSI         float64           `json:"rsi"`
}

func viewWatch(w *chart.Watch) *watchView {
	if w == nil {
		return nil
	}
	v := &watchView{Confirm: w.Confirm, Target: w.Target, Projected: w.Projected, Stop: w.Stop, RewardRisk: w.RewardRisk, Pace: w.Pace,
		Turns:       mapped(w.Turns, func(t chart.Turn) turnView { return turnView{Horizon: string(t.Horizon), Price: t.Price} }),
		VolumeRatio: w.VolumeRatio, RSI: w.RSI}
	if h := w.History; h != nil {
		v.History = &watchHistoryView{Episodes: h.Episodes, Target: h.Target, Stop: h.Stop, ToTarget: h.ToTarget, ToStop: h.ToStop}
	}
	return v
}

type averageView struct {
	Name  string  `json:"name"`
	Value float64 `json:"value"`
}

type zoneView struct {
	Low      float64  `json:"low"`
	High     float64  `json:"high"`
	Strength int      `json:"strength"`
	Touches  []string `json:"touches"`
}

type horizonView struct {
	Horizon    string        `json:"horizon"`
	Interval   string        `json:"interval"`
	Trend      string        `json:"trend"`
	Average    averageView   `json:"average"`
	Line       *lineView     `json:"line,omitempty"`
	Pivots     []pivotView   `json:"pivots"`
	Zones      []zoneView    `json:"zones"`
	Support    *zoneView     `json:"support,omitempty"`
	Resistance *zoneView     `json:"resistance,omitempty"`
	Patterns   []patternView `json:"patterns"`
	Figure     *figureView   `json:"figure,omitempty"`
}

type figureView struct {
	Kind      string      `json:"kind"`
	Points    []pointView `json:"points"`
	Line      lineView    `json:"line"`
	Other     *lineView   `json:"other,omitempty"`
	Direction string      `json:"direction,omitempty"`
	Broken    bool        `json:"broken"`
	Target    *float64    `json:"target,omitempty"`
}

func viewFigure(f *chart.Figure) *figureView {
	if f == nil {
		return nil
	}
	return &figureView{Kind: string(f.Kind), Points: mapped(f.Points, viewPoint), Line: *viewLine(&f.Line),
		Other: viewLine(f.Other), Direction: string(f.Direction), Broken: f.Broken, Target: f.Target}
}

type sharedView struct {
	Price    float64  `json:"price"`
	Horizons []string `json:"horizons"`
}

type agreementView struct {
	Kind      string       `json:"kind"`
	Direction string       `json:"direction"`
	Shared    []sharedView `json:"shared"`
}

func viewZone(z chart.Zone) zoneView {
	return zoneView{Low: z.Low, High: z.High, Strength: z.Strength, Touches: mapped(z.Touches, formatDate)}
}

func viewLine(l *chart.Line) *lineView {
	if l == nil {
		return nil
	}
	return &lineView{From: viewPoint(l.From), To: viewPoint(l.To)}
}

func viewPoint(p chart.Point) pointView { return pointView{formatDate(p.Date), p.Price} }

func viewPivot(p chart.Pivot) pivotView {
	return pivotView{Date: formatDate(p.Date), Price: p.Price, Kind: string(p.Kind)}
}

func viewPattern(p chart.Pattern) patternView {
	return patternView{Date: formatDate(p.Date), Candle: string(p.Candle)}
}

func viewHorizon(h chart.HorizonAnalysis) horizonView {
	interval := chart.Daily
	if h.Horizon == chart.Long {
		interval = chart.Weekly
	}
	view := horizonView{Horizon: string(h.Horizon), Interval: string(interval), Trend: string(h.Trend),
		Average: averageView{string(h.Average), h.AverageValue}, Line: viewLine(h.Line),
		Pivots: mapped(h.Pivots, viewPivot), Zones: mapped(h.Zones, viewZone), Patterns: mapped(h.Patterns, viewPattern),
		Figure: viewFigure(h.Figure)}
	if h.Support != nil {
		view.Support = new(viewZone(*h.Support))
	}
	if h.Resistance != nil {
		view.Resistance = new(viewZone(*h.Resistance))
	}
	return view
}

type greeksView struct {
	Delta float64 `json:"delta"`
	Gamma float64 `json:"gamma"`
	Theta float64 `json:"theta"`
	Vega  float64 `json:"vega"`
}

type optionView struct {
	Ticker     string      `json:"ticker"`
	URI        string      `json:"uri"`
	Underlying string      `json:"underlying"`
	Expiry     string      `json:"expiry"`
	Date       string      `json:"date"`
	Kind       string      `json:"kind"`
	Style      string      `json:"style"`
	Strike     float64     `json:"strike"`
	Open       float64     `json:"open"`
	High       float64     `json:"high"`
	Low        float64     `json:"low"`
	Close      float64     `json:"close"`
	Bid        *float64    `json:"bid,omitempty"`
	Ask        *float64    `json:"ask,omitempty"`
	Trades     int         `json:"trades"`
	Quantity   int64       `json:"quantity"`
	Volume     float64     `json:"volume"`
	Spot       float64     `json:"spot"`
	Volatility *float64    `json:"volatility,omitempty"`
	Greeks     *greeksView `json:"greeks,omitempty"`
	// From the files PR and PE of B3.
	OpenInterest        *int64   `json:"open_interest,omitempty"`
	ReferencePremium    *float64 `json:"reference_premium,omitempty"`
	ReferenceVolatility *float64 `json:"reference_volatility,omitempty"`
}

type chainView struct {
	Asset    assetView    `json:"asset"`
	Expiries []string     `json:"expiries"`
	Expiry   string       `json:"expiry,omitempty"`
	Options  []optionView `json:"options"`
}

func mapped[S, T any](items []S, view func(S) T) []T {
	views := make([]T, len(items))
	for i, item := range items {
		views[i] = view(item)
	}
	return views
}

func formatDate(d time.Time) string { return d.Format(time.DateOnly) }

func viewBar(b market.AssetBar) barView {
	return barView{Date: formatDate(b.Date), Open: b.Open, High: b.High, Low: b.Low, Close: b.Close, Average: b.Average,
		Trades: b.Trades, Quantity: b.Quantity, Volume: b.Volume, Volatility: b.Volatility}
}

func viewAsset(a market.AssetBar) assetView {
	return assetView{Ticker: a.Ticker, URI: market.AssetURI(a.Ticker), ISIN: a.ISIN, Name: a.Name, Class: a.Class,
		Kind: string(a.Kind), LastBar: viewBar(a), Change: a.Change, Closes: a.Closes}
}

func viewOption(o market.OptionQuote) optionView {
	view := optionView{
		Ticker: o.Ticker, URI: market.OptionURI(o.Ticker, o.Expiry), Underlying: o.Underlying, Expiry: formatDate(o.Expiry),
		Date: formatDate(o.Date), Kind: string(o.Kind), Style: string(o.Style), Strike: o.Strike,
		Open: o.Open, High: o.High, Low: o.Low, Close: o.Close, Bid: o.Bid, Ask: o.Ask,
		Trades: o.Trades, Quantity: o.Quantity, Volume: o.Volume, Spot: o.Spot,
		OpenInterest: o.OpenInterest, ReferencePremium: o.ReferencePremium, ReferenceVolatility: o.ReferenceVolatility,
	}
	if v := o.Valuation; v != nil {
		view.Volatility, view.Greeks = &v.Volatility, new(greeksView(v.Greeks))
	}
	return view
}

func viewCalendar(c calendar.Context) calendarView {
	view := calendarView{
		Date: formatDate(c.Date), Session: c.Session, ISOWeek: c.ISOWeek, WeekOfMonth: c.WeekOfMonth,
		SessionsToExpiry: c.SessionsToExpiry, HolidayEve: c.HolidayEve, Carnival: c.Carnival, YearEnd: c.YearEnd,
		BrazilElection: c.BrazilElection, USElection: c.USElection, WorldCup: c.WorldCup, Olympics: c.Olympics,
	}
	if c.CopomKnown {
		view.SessionsToCopom = &c.SessionsToCopom
	}
	return view
}

func viewAnalysis(a appmarket.Analysis) analysisView {
	view := analysisView{Ticker: a.Ticker, Date: formatDate(a.Date), Close: a.Close, Sessions: a.Sessions,
		Volatility: a.Volatility, Calendar: viewCalendar(a.Calendar), Outdated: a.Outdated, Watch: viewWatch(a.Watch)}
	if c := a.Chart; c != nil {
		view.Chart = &chartView{
			Regime: string(c.Regime), Score: c.Score, Candle: string(c.Candle), Support: c.Support, Resistance: c.Resistance,
			Checks:     mapped(c.Checks, func(check chart.Check) checkView { return checkView(check) }),
			Indicators: indicatorsView(c.Indicators),
			Readings:   viewReadings(c.Readings),
			Ranges:     mapped(c.Ranges, func(e chart.Extremes) rangeView { return rangeView(e) }),
			Pivots:     mapped(c.Pivots, viewPivot),
			Patterns:   mapped(c.Patterns, viewPattern),
			Setups:     mapped(c.Setups, viewSetup),
			Decision: decisionView{Action: string(c.Decision.Action), Direction: string(c.Decision.Direction),
				Reason: string(c.Decision.Reason), Trigger: c.Decision.Trigger, Held: c.Decision.Held,
				Against: mapped(chart.Against(c.Decision, a.Horizons), func(h chart.Horizon) string { return string(h) })},
		}
		view.Chart.Trend = viewLine(c.Trend)
	}
	if a.VolatilityRank != nil {
		view.VolatilityRank = new(rankView(*a.VolatilityRank))
	}
	view.IVReading = ivReadings[a.Bracket]
	if view.IVReading == "" {
		view.IVReading = ivReadings[strategy.Unknown]
	}
	view.Horizons = mapped(a.Horizons, viewHorizon)
	if g := a.Agreement; g != nil {
		view.Agreement = &agreementView{Kind: string(g.Kind), Direction: string(g.Direction),
			Shared: mapped(g.Shared, func(s chart.SharedLevel) sharedView {
				return sharedView{Price: s.Price, Horizons: mapped(s.Horizons, func(h chart.Horizon) string { return string(h) })}
			})}
	}
	return view
}

func (d API) listAssets(c *gin.Context) {
	limit, ok := pageSize(c)
	if !ok {
		return
	}
	filter := market.AssetFilter{Search: c.Query("search"), Kind: market.AssetKind(c.Query("kind")),
		Order: market.AssetOrder(c.DefaultQuery("sort", string(market.ByTicker))), Limit: limit + 1}
	if !slices.Contains([]market.AssetKind{"", market.Stock, market.Fund, market.BDR, market.Index}, filter.Kind) {
		invalidParameter(c, "kind")
		return
	}
	if !slices.Contains(market.AssetOrders(), filter.Order) {
		invalidParameter(c, "sort")
		return
	}
	if !readAssetCursor(c.Query("cursor"), &filter) {
		invalidParameter(c, "cursor")
		return
	}
	if len([]rune(filter.Search)) > maxSearch {
		invalidParameter(c, "search")
		return
	}
	found, err := d.Market.Assets(c.Request.Context(), filter)
	if err != nil {
		d.fail(c, err)
		return
	}
	var next string
	if len(found) > limit { // the extra asset shows that another page follows
		found = found[:limit]
		next = found[limit-1].Ticker
		if filter.Order != market.ByTicker {
			next = fmt.Sprintf("%s:%d", filter.Order, filter.Offset+limit)
		}
	}
	c.JSON(http.StatusOK, list[assetView]{Items: mapped(found, viewAsset), NextCursor: next})
}

// maxAssetOffset is far more than the assets of B3.
const maxAssetOffset = 100000

// readAssetCursor reads the ticker after which the order by ticker goes on,
// or the order and position of another order. A cursor of another order is
// invalid.
func readAssetCursor(cursor string, filter *market.AssetFilter) bool {
	if cursor == "" {
		return true
	}
	if filter.Order == market.ByTicker {
		filter.After = cursor
		return tickerPattern.MatchString(cursor)
	}
	order, position, found := strings.Cut(cursor, ":")
	offset, err := strconv.Atoi(position)
	if !found || order != string(filter.Order) || err != nil || offset < 0 || offset > maxAssetOffset {
		return false
	}
	filter.Offset = offset
	return true
}

func (d API) getAsset(c *gin.Context) {
	ticker, ok := pathTicker(c)
	if !ok {
		return
	}
	found, err := d.Market.Asset(c.Request.Context(), ticker)
	if err != nil {
		d.fail(c, err)
		return
	}
	view := assetDetailView{Asset: viewAsset(found.AssetBar)}
	if q := found.Quote; q != nil {
		view.DelayedQuote = &delayedQuoteView{Price: q.Price, Open: q.Open, High: q.High, Low: q.Low, Change: q.Change,
			DelayMinutes: quoteDelay, FetchedAt: q.FetchedAt}
	}
	c.JSON(http.StatusOK, view)
}

// intradayMinutes are the intervals shorter than a day.
var intradayMinutes = map[string]int{"5m": 5, "15m": 15, "30m": 30, "60m": 60, "120m": 120, "240m": 240}

func viewIntraday(b market.IntradayBar) barView {
	view := barView{Date: b.Start.Format(time.DateOnly), Time: &b.Start, Open: b.Open, High: b.High, Low: b.Low, Close: b.Close,
		Trades: b.Trades, Quantity: b.Quantity, Volume: b.Volume, Provisional: b.Provisional}
	if b.Quantity > 0 {
		view.Average = b.Volume / float64(b.Quantity)
	}
	return view
}

func (d API) listBars(c *gin.Context) {
	ticker, ok := pathTicker(c)
	if !ok {
		return
	}
	to, ok := queryDate(c, "to", calendar.Today(time.Now()))
	if !ok {
		return
	}
	limit, ok := queryInt(c, "limit", defaultBars, maxBars)
	if !ok {
		return
	}
	if minutes, ok := intradayMinutes[c.Query("interval")]; ok {
		found, err := d.Market.Intraday(c.Request.Context(), ticker, to, limit, minutes)
		if err != nil {
			d.fail(c, err)
			return
		}
		c.JSON(http.StatusOK, list[barView]{Items: mapped(found, viewIntraday)})
		return
	}
	interval := chart.Interval(c.DefaultQuery("interval", string(chart.Daily)))
	if !slices.Contains([]chart.Interval{chart.Daily, chart.Weekly, chart.Monthly}, interval) {
		invalidParameter(c, "interval")
		return
	}
	adjusted, ok := queryBool(c, "adjusted", true)
	if !ok {
		return
	}
	found, err := d.Market.Bars(c.Request.Context(), ticker, to, limit, interval, adjusted)
	if err != nil {
		d.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, list[barView]{Items: mapped(found, viewBar)})
}

func (d API) analyseAsset(c *gin.Context) {
	ticker, ok := pathTicker(c)
	if !ok {
		return
	}
	to, ok := queryDate(c, "to", calendar.Today(time.Now()))
	if !ok {
		return
	}
	found, err := d.AnalyseAsset.Execute(c.Request.Context(), ticker, to)
	if err != nil {
		d.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, viewAnalysis(found))
}

type gammaLevelsView struct {
	CallWall      float64  `json:"call_wall"`
	PutWall       float64  `json:"put_wall"`
	Flip          *float64 `json:"flip,omitempty"`
	MaxPain       float64  `json:"max_pain"`
	MaxPainExpiry string   `json:"max_pain_expiry"`
	Net           float64  `json:"net"`
	Containment   bool     `json:"containment"`
}

type gammaView struct {
	Underlying string           `json:"underlying"`
	Date       string           `json:"date"`
	Spot       float64          `json:"spot"`
	Levels     *gammaLevelsView `json:"levels,omitempty"`
}

func (d API) readGamma(c *gin.Context) {
	ticker, ok := pathTicker(c)
	if !ok {
		return
	}
	r, err := d.ReadGamma.Execute(c.Request.Context(), ticker)
	if err != nil {
		d.fail(c, err)
		return
	}
	view := gammaView{Underlying: r.Ticker, Date: formatDate(r.Date), Spot: r.Spot}
	if g := r.Gamma; g != nil {
		view.Levels = &gammaLevelsView{CallWall: g.CallWall, PutWall: g.PutWall, Flip: g.Flip, MaxPain: g.MaxPain,
			MaxPainExpiry: formatDate(g.MaxPainExpiry), Net: g.Net, Containment: g.Containment}
	}
	c.JSON(http.StatusOK, view)
}

func (d API) getOptionChain(c *gin.Context) {
	ticker, ok := pathTicker(c)
	if !ok {
		return
	}
	expiry, ok := queryDate(c, "expiry", time.Time{})
	if !ok {
		return
	}
	found, err := d.Market.Chain(c.Request.Context(), ticker, expiry)
	if err != nil {
		d.fail(c, err)
		return
	}
	view := chainView{Asset: viewAsset(found.Asset), Expiries: mapped(found.Expiries, formatDate), Options: mapped(found.Options, viewOption)}
	if !found.Expiry.IsZero() {
		view.Expiry = formatDate(found.Expiry)
	}
	c.JSON(http.StatusOK, view)
}

func (d API) getOption(c *gin.Context) {
	ticker, ok := pathTicker(c)
	if !ok {
		return
	}
	expiry, ok := queryDate(c, "expiry", time.Time{})
	if !ok {
		return
	}
	if expiry.IsZero() {
		invalidParameter(c, "expiry")
		return
	}
	found, err := d.Market.Option(c.Request.Context(), ticker, expiry)
	if err != nil {
		d.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, viewOption(found))
}

func getCalendarDay(c *gin.Context) {
	date, ok := parseDate(c.Param("date"))
	if !ok {
		invalidParameter(c, "date")
		return
	}
	c.JSON(http.StatusOK, viewCalendar(calendar.ContextOf(date)))
}

func pathTicker(c *gin.Context) (string, bool) {
	ticker := c.Param("ticker")
	if !tickerPattern.MatchString(ticker) {
		invalidParameter(c, "ticker")
		return "", false
	}
	return ticker, true
}

// parseDate accepts only years for which the calendar makes sense.
func parseDate(text string) (time.Time, bool) {
	date, err := time.Parse(time.DateOnly, text)
	return date, err == nil && date.Year() >= earliestYear && date.Year() <= time.Now().Year()+farthestYears
}

func queryDate(c *gin.Context, name string, missing time.Time) (time.Time, bool) {
	text := c.Query(name)
	if text == "" {
		return missing, true
	}
	date, ok := parseDate(text)
	if !ok {
		invalidParameter(c, name)
	}
	return date, ok
}
