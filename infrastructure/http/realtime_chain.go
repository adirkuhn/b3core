package httpapi

import (
	"errors"
	"math"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	apprealtime "github.com/adirkuhn/b3core/application/realtime"
	appstrategy "github.com/adirkuhn/b3core/application/strategy"
	"github.com/adirkuhn/b3core/domain/realtime"
)

type liveOptionView struct {
	Ticker     string     `json:"ticker"`
	Mid        float64    `json:"mid"`
	Volatility float64    `json:"volatility"`
	Greeks     greeksView `json:"greeks"`
	QuotedAt   time.Time  `json:"quoted_at"`
}

type liveChainView struct {
	Ticker   string           `json:"ticker"`
	Source   string           `json:"source"`
	Spot     float64          `json:"spot"`
	QuotedAt time.Time        `json:"quoted_at"`
	Expiry   string           `json:"expiry"`
	Items    []liveOptionView `json:"items"`
}

func (d API) getRealtimeLiveChain(c *gin.Context) {
	ticker := c.Param("ticker")
	if !realtime.IsTicker(ticker) || realtime.IsOption(ticker) {
		invalidParameter(c, "ticker")
		return
	}
	var expiry *time.Time
	if text := c.Query("expiry"); text != "" {
		day, err := time.Parse(time.DateOnly, text)
		if err != nil {
			invalidParameter(c, "expiry")
			return
		}
		expiry = &day
	}
	got, err := d.RealtimeLiveChain.Execute(c.Request.Context(), userOf(c), ticker, expiry)
	if errors.Is(err, realtime.ErrInvalid) {
		invalidParameter(c, "expiry")
		return
	}
	if err != nil {
		d.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, liveChainOf(ticker, got))
}

func liveChainOf(ticker string, got apprealtime.LiveChainOutput) liveChainView {
	view := liveChainView{Ticker: ticker, Source: realtime.Profit, Spot: got.Spot, QuotedAt: got.QuotedAt.UTC(),
		Expiry: got.Expiry.Format(time.DateOnly), Items: make([]liveOptionView, len(got.Items))}
	for i, o := range got.Items {
		g := o.Greeks
		view.Items[i] = liveOptionView{Ticker: o.Ticker, Mid: math.Round(o.Mid*1e4) / 1e4, Volatility: o.Volatility,
			Greeks: greeksView{g.Delta, g.Gamma, g.Theta, g.Vega}, QuotedAt: o.QuotedAt.UTC()}
	}
	return view
}

// liveIdeasLimit is how many previews of live ideas a user asks in a minute:
// each runs the engine.
const liveIdeasLimit = 6

// pricedIdeasLimit is how many times a user prices the ideas again in a
// minute: a page every 5 seconds, two pages with room.
const pricedIdeasLimit = 30

type legPriceView struct {
	Ticker   string     `json:"ticker"`
	Priced   string     `json:"priced"`
	QuotedAt *time.Time `json:"quoted_at,omitempty"`
	Kept     string     `json:"kept,omitempty"`
}

type liveIdeaView struct {
	Underlying      string            `json:"underlying"`
	Date            string            `json:"date"`
	Structure       string            `json:"structure"`
	Regime          string            `json:"regime"`
	Bracket         string            `json:"iv_bracket"`
	Season          string            `json:"season"`
	Expiry          string            `json:"expiry"`
	Legs            []legView         `json:"legs"`
	Priced          []legPriceView    `json:"priced"`
	Payoff          []payoffPointView `json:"payoff,omitempty"`
	Cost            float64           `json:"cost"`
	MaxProfit       *float64          `json:"max_profit,omitempty"`
	MaxLoss         *float64          `json:"max_loss,omitempty"`
	Breakevens      []float64         `json:"breakevens"`
	Levels          levelsView        `json:"levels"`
	ProbChart       float64           `json:"prob_chart"`
	ProbTheoretical float64           `json:"prob_theoretical"`
	ProbHistorical  *historyView      `json:"prob_historical,omitempty"`
	Plan            *planView         `json:"plan,omitempty"`
	Returns         *returnsView      `json:"returns,omitempty"`
	Outlook         *outlookView      `json:"outlook,omitempty"`
}

type liveIdeasView struct {
	Ticker   string         `json:"ticker"`
	Source   string         `json:"source"`
	Spot     float64        `json:"spot"`
	QuotedAt time.Time      `json:"quoted_at"`
	Date     string         `json:"date"`
	Items    []liveIdeaView `json:"items"`
}

func (d API) suggestRealtimeIdeas(c *gin.Context) {
	ticker := c.Param("ticker")
	if !realtime.IsTicker(ticker) || realtime.IsOption(ticker) {
		invalidParameter(c, "ticker")
		return
	}
	if _, reset, ok := d.Limiter.Take("live ideas of "+userOf(c).UserID.String(), liveIdeasLimit); !ok {
		refuseBusy(c, reset)
		return
	}
	got, err := d.RealtimeIdeas.Execute(c.Request.Context(), userOf(c), ticker)
	if err != nil {
		d.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, viewLiveIdeas(ticker, got))
}

// priceRealtimeIdeas answers the ideas last built, priced at the book of now.
// It runs no engine, but reads the family of the share each time.
func (d API) priceRealtimeIdeas(c *gin.Context) {
	ticker := c.Param("ticker")
	if !realtime.IsTicker(ticker) || realtime.IsOption(ticker) {
		invalidParameter(c, "ticker")
		return
	}
	if _, reset, ok := d.Limiter.Take("priced ideas of "+userOf(c).UserID.String(), pricedIdeasLimit); !ok {
		refuseBusy(c, reset)
		return
	}
	got, err := d.RealtimeIdeas.Priced(c.Request.Context(), userOf(c), ticker)
	if err != nil {
		d.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, viewLiveIdeas(ticker, got))
}

func viewLiveIdeas(ticker string, got appstrategy.LiveIdeas) liveIdeasView {
	view := liveIdeasView{Ticker: ticker, Source: realtime.Profit, Spot: got.Spot, QuotedAt: got.QuotedAt.UTC(),
		Date: formatDate(got.Date), Items: make([]liveIdeaView, len(got.Items))}
	for i, idea := range got.Items {
		view.Items[i] = viewLiveIdea(idea)
	}
	return view
}

func viewLiveIdea(idea appstrategy.LiveIdea) liveIdeaView {
	v := viewSuggestion(idea.Suggestion)
	out := liveIdeaView{Underlying: v.Underlying, Date: v.Date, Structure: v.Structure, Regime: v.Regime, Bracket: v.Bracket,
		Season: v.Season, Expiry: v.Expiry, Legs: v.Legs, Payoff: v.Payoff, Cost: v.Cost, MaxProfit: v.MaxProfit, MaxLoss: v.MaxLoss,
		Breakevens: v.Breakevens, Levels: v.Levels, ProbChart: v.ProbChart, ProbTheoretical: v.ProbTheoretical,
		ProbHistorical: v.ProbHistorical, Plan: v.Plan, Returns: v.Returns, Outlook: v.Outlook, Priced: make([]legPriceView, len(idea.Priced))}
	for i, p := range idea.Priced {
		out.Priced[i] = legPriceView{Ticker: p.Ticker, Priced: "close", Kept: string(p.Kept)}
		if p.Live {
			out.Priced[i].Priced = realtime.Profit
			if !p.QuotedAt.IsZero() {
				out.Priced[i].QuotedAt = new(p.QuotedAt.UTC())
			}
		}
	}
	return out
}

type spreadStatView struct {
	Ticker    string   `json:"ticker"`
	Minutes   int      `json:"minutes"`
	BothSides int      `json:"both_sides"`
	Median    *float64 `json:"median,omitempty"`
	P90       *float64 `json:"p90,omitempty"`
}

type realtimeStatsView struct {
	Ticker     string           `json:"ticker"`
	Source     string           `json:"source"`
	Minutes    int              `json:"minutes"`
	Volatility *float64         `json:"volatility,omitempty"`
	Spreads    []spreadStatView `json:"spreads"`
}

func (d API) getRealtimeStats(c *gin.Context) {
	ticker := c.Param("ticker")
	if !realtime.IsTicker(ticker) || realtime.IsOption(ticker) {
		invalidParameter(c, "ticker")
		return
	}
	got, err := d.RealtimeQuotes.Stats(c.Request.Context(), userOf(c), ticker)
	if err != nil {
		d.fail(c, err)
		return
	}
	view := realtimeStatsView{Ticker: ticker, Source: realtime.Profit, Minutes: got.Minutes, Volatility: got.Volatility,
		Spreads: make([]spreadStatView, len(got.Spreads))}
	for i, s := range got.Spreads {
		view.Spreads[i] = spreadStatView{Ticker: s.Ticker, Minutes: s.Minutes, BothSides: s.BothSides, Median: s.Median, P90: s.P90}
	}
	c.JSON(http.StatusOK, view)
}
