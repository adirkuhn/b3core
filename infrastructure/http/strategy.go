package httpapi

import (
	"cmp"
	"net/http"
	"regexp"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	appjournal "github.com/adirkuhn/b3core/application/journal"
	appstrategy "github.com/adirkuhn/b3core/application/strategy"
	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/journal"
	"github.com/adirkuhn/b3core/domain/strategy"
)

type legView struct {
	Side       string  `json:"side"`
	Instrument string  `json:"instrument"`
	Ticker     string  `json:"ticker"`
	Strike     float64 `json:"strike,omitempty"`
	Price      float64 `json:"price"`
	Quantity   int     `json:"quantity,omitempty"`
	Expiry     string  `json:"expiry,omitempty"`
}

type payoffPointView struct {
	Price  float64 `json:"price"`
	Profit float64 `json:"profit"`
}

func viewLegs(legs strategy.Position) []legView {
	views := make([]legView, len(legs))
	for i, l := range legs {
		views[i] = legView{Side: string(l.Side), Instrument: string(l.Instrument), Ticker: l.Ticker, Strike: l.Strike, Price: l.Price, Quantity: l.Quantity}
		if l.Later != nil {
			views[i].Expiry = formatDate(l.Later.Expiry)
		}
	}
	return views
}

type levelsView struct {
	Entry       float64  `json:"entry"`
	StopLower   *float64 `json:"stop_lower,omitempty"`
	StopUpper   *float64 `json:"stop_upper,omitempty"`
	TargetLower *float64 `json:"target_lower,omitempty"`
	TargetUpper *float64 `json:"target_upper,omitempty"`
}

type historyView struct {
	Rate  float64 `json:"rate"`
	Wins  int     `json:"wins"`
	Cases int     `json:"cases"`
	Scope string  `json:"scope"`
}

type planView struct {
	ExitBy         string   `json:"exit_by"`
	MaxCost        *float64 `json:"max_cost,omitempty"`
	TakeProfit     *float64 `json:"take_profit,omitempty"`
	PartialAt      *float64 `json:"partial_at,omitempty"`
	Trigger        string   `json:"trigger,omitempty"`
	Protection     *float64 `json:"protection,omitempty"`
	Danger         *float64 `json:"danger,omitempty"`
	ProfitAtTarget *float64 `json:"profit_at_target,omitempty"`
	Roll           bool     `json:"roll,omitempty"`
	BuyBack        *float64 `json:"buy_back,omitempty"`
	AnnualRate     *float64 `json:"annual_rate,omitempty"`
	Margin         *float64 `json:"margin,omitempty"`
	TypicalMove    *float64 `json:"typical_move,omitempty"`
	PricedMove     *float64 `json:"priced_move,omitempty"`
	ProfitTarget   *float64 `json:"profit_target,omitempty"`
	StopLoss       *float64 `json:"stop_loss,omitempty"`
}

type returnsView struct {
	Capital   float64  `json:"capital"`
	Max       float64  `json:"max"`
	PerYear   *float64 `json:"per_year,omitempty"`
	CDIPeriod float64  `json:"cdi_period"`
	CDIShare  float64  `json:"cdi_share"`
	Fees      float64  `json:"fees,omitempty"`
	MinProfit *float64 `json:"min_profit,omitempty"`
}

func viewPlan(p *strategy.Plan) *planView {
	if p == nil {
		return nil
	}
	return &planView{ExitBy: formatDate(p.ExitBy), MaxCost: p.MaxCost, TakeProfit: p.TakeProfit, PartialAt: p.PartialAt,
		Trigger: string(p.Trigger), Protection: p.Protection, Danger: p.Danger, ProfitAtTarget: p.ProfitAtTarget, Roll: p.Roll, BuyBack: p.BuyBack,
		AnnualRate: p.AnnualRate, Margin: p.Margin, TypicalMove: p.TypicalMove, PricedMove: p.PricedMove,
		ProfitTarget: p.ProfitTarget, StopLoss: p.StopLoss}
}

func viewReturns(r *strategy.Returns) *returnsView {
	if r == nil {
		return nil
	}
	return new(returnsView(*r))
}

type suggestionView struct {
	ID              uuid.UUID         `json:"id"`
	URI             string            `json:"uri"`
	Underlying      string            `json:"underlying"`
	Date            string            `json:"date"`
	Structure       string            `json:"structure"`
	Regime          string            `json:"regime"`
	Bracket         string            `json:"iv_bracket"`
	Season          string            `json:"season"`
	Expiry          string            `json:"expiry"`
	Legs            []legView         `json:"legs"`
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
	Status          string            `json:"status"`
	CreatedAt       time.Time         `json:"created_at"`
}

type triggerView struct {
	Kind  string  `json:"kind"`
	Price float64 `json:"price"`
	Wins  *int    `json:"wins,omitempty"`
	Cases *int    `json:"cases,omitempty"`
}

type outlookView struct {
	Aim      string        `json:"aim"`
	Fit      string        `json:"fit"`
	Reason   string        `json:"reason,omitempty"`
	Now      bool          `json:"now"`
	Trigger  *triggerView  `json:"trigger,omitempty"`
	Evidence *evidenceView `json:"evidence,omitempty"`
}

type conditionView struct {
	Name  string  `json:"name"`
	Met   bool    `json:"met"`
	Value float64 `json:"value"`
	Limit float64 `json:"limit"`
}

type evidenceView struct {
	Close      float64         `json:"close"`
	Price      float64         `json:"price"`
	Regime     string          `json:"regime"`
	Score      float64         `json:"score"`
	Support    float64         `json:"support"`
	Resistance float64         `json:"resistance"`
	Conditions []conditionView `json:"conditions"`
	Checks     []checkView     `json:"checks"`
	Indicators indicatorsView  `json:"indicators"`
	Watch      *watchView      `json:"watch,omitempty"`
}

func viewEvidence(e *strategy.Evidence) *evidenceView {
	if e == nil {
		return nil
	}
	return &evidenceView{Close: e.Close, Price: e.Price, Regime: string(e.Regime), Score: e.Score, Support: e.Support, Resistance: e.Resistance,
		Conditions: mapped(e.Conditions, func(c chart.Condition) conditionView { return conditionView{string(c.Name), c.Met, c.Value, c.Limit} }),
		Checks:     mapped(e.Checks, func(c chart.Check) checkView { return checkView(c) }),
		Indicators: indicatorsView(e.Indicators), Watch: viewWatch(e.Watch)}
}

func viewOutlook(o *strategy.Outlook) *outlookView {
	if o == nil {
		return nil
	}
	view := &outlookView{Aim: string(o.Aim), Fit: string(o.Fit), Reason: string(o.Reason), Now: o.Now, Evidence: viewEvidence(o.Evidence)}
	if t := o.Trigger; t != nil {
		view.Trigger = &triggerView{Kind: string(t.Kind), Price: t.Price}
		if t.Cases > 0 {
			view.Trigger.Wins, view.Trigger.Cases = &t.Wins, &t.Cases
		}
	}
	return view
}

func viewSuggestion(s strategy.Suggestion) suggestionView {
	view := suggestionView{
		ID: s.ID, URI: s.URI(), Underlying: s.Underlying, Date: formatDate(s.Date), Structure: string(s.Key.Structure),
		Regime: string(s.Regime), Bracket: string(s.Bracket), Season: string(s.Season), Expiry: formatDate(s.Expiry),
		Legs: viewLegs(s.Legs),
		Cost: s.Legs.Cost(), Breakevens: append([]float64{}, s.Legs.Breakevens()...), Levels: levelsView(s.Levels),
		ProbChart: s.ProbChart, ProbTheoretical: s.ProbTheoretical, Status: string(s.Status), CreatedAt: s.CreatedAt,
	}
	if loss, limited := s.Legs.MaxLoss(); limited {
		view.MaxLoss = &loss
	}
	if profit, limited := s.Legs.MaxProfit(); limited {
		view.MaxProfit = &profit
	}
	for _, c := range s.Legs.Curve() {
		view.Payoff = append(view.Payoff, payoffPointView{Price: c.Price, Profit: c.Profit})
	}
	view.Plan = viewPlan(s.Plan)
	view.Returns = viewReturns(s.Returns)
	view.Outlook = viewOutlook(s.Outlook)
	if h := s.History; h != nil {
		view.ProbHistorical = &historyView{Rate: h.Rate(), Wins: h.Wins, Cases: h.Cases, Scope: string(h.Scope)}
	}
	return view
}

// structurePattern is the form of a structure name; the contract lists them.
var structurePattern = regexp.MustCompile(`^[a-z_]{1,40}$`)

// marketIdeaView is a suggestion of the engine that belongs to nobody.
type marketIdeaView struct {
	Underlying      string            `json:"underlying"`
	Date            string            `json:"date"`
	Structure       string            `json:"structure"`
	Regime          string            `json:"regime"`
	Bracket         string            `json:"iv_bracket"`
	Season          string            `json:"season"`
	Expiry          string            `json:"expiry"`
	Legs            []legView         `json:"legs"`
	Payoff          []payoffPointView `json:"payoff,omitempty"`
	Cost            float64           `json:"cost"`
	MaxProfit       *float64          `json:"max_profit,omitempty"`
	MaxLoss         *float64          `json:"max_loss,omitempty"`
	Breakevens      []float64         `json:"breakevens"`
	Levels          levelsView        `json:"levels"`
	ProbChart       float64           `json:"prob_chart"`
	ProbTheoretical float64           `json:"prob_theoretical"`
	Plan            *planView         `json:"plan,omitempty"`
	Returns         *returnsView      `json:"returns,omitempty"`
}

func viewMarketIdea(s strategy.Scenario) marketIdeaView {
	v := viewSuggestion(strategy.Suggestion{Key: s.Key, Date: s.Date, Idea: *s.Idea})
	return marketIdeaView{Underlying: v.Underlying, Date: v.Date, Structure: v.Structure, Regime: v.Regime, Bracket: v.Bracket,
		Season: v.Season, Expiry: v.Expiry, Legs: v.Legs, Payoff: v.Payoff, Cost: v.Cost, MaxProfit: v.MaxProfit, MaxLoss: v.MaxLoss,
		Breakevens: v.Breakevens, Levels: v.Levels, ProbChart: v.ProbChart, ProbTheoretical: v.ProbTheoretical, Plan: v.Plan, Returns: v.Returns}
}

type marketIdeaPage struct {
	Items      []marketIdeaView `json:"items"`
	Total      int              `json:"total"`
	NextCursor string           `json:"next_cursor,omitempty"`
}

func (d API) listMarketIdeas(c *gin.Context) {
	f := strategy.IdeaFilter{Structure: strategy.Structure(c.Query("structure")), Underlying: c.Query("ticker")}
	if f.Structure != "" && (!structurePattern.MatchString(string(f.Structure)) || f.Structure == strategy.Custom) {
		invalidParameter(c, "structure")
		return
	}
	if f.Underlying != "" && !tickerPattern.MatchString(f.Underlying) {
		invalidParameter(c, "ticker")
		return
	}
	odds, ok := queryOption(c, "sort", string(strategy.ByTheoretical), string(strategy.ByChart))
	if !ok {
		return
	}
	f.Odds = strategy.Odds(cmp.Or(odds, string(strategy.ByTheoretical)))
	if f.Offset, f.Limit, ok = offsetPage(c); !ok {
		return
	}
	found, total, err := d.MarketIdeas.Execute(c.Request.Context(), f)
	if err != nil {
		d.fail(c, err)
		return
	}
	view := marketIdeaPage{Items: mapped(found, viewMarketIdea), Total: total}
	if f.Offset+len(found) < total {
		view.NextCursor = strconv.Itoa(f.Offset + len(found))
	}
	c.JSON(http.StatusOK, view)
}

func (d API) suggestStrategies(c *gin.Context) {
	ticker, ok := pathTicker(c)
	if !ok {
		return
	}
	found, err := d.SuggestStrategies.Execute(c.Request.Context(), appstrategy.SuggestInput{User: userOf(c), Ticker: ticker, Origin: originOf(c)})
	if err != nil {
		d.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, list[suggestionView]{Items: mapped(found, viewSuggestion)})
}

// newest lists the suggestions by creation instead of by a chance.
const newest = "newest"

func (d API) listSuggestions(c *gin.Context) {
	status, ok := queryOption(c, "status", string(strategy.Open), string(strategy.Executed), string(strategy.Ignored))
	if !ok {
		return
	}
	order, ok := queryOption(c, "sort", string(strategy.ByTheoretical), string(strategy.ByHistorical), string(strategy.ByChart), newest)
	if !ok {
		return
	}
	f := strategy.Filter{Status: strategy.Status(status), Odds: strategy.Odds(cmp.Or(order, string(strategy.ByTheoretical)))}
	if order == newest {
		f.Odds = ""
		f.Before, f.Limit, ok = idPage(c)
	} else {
		f.Offset, f.Limit, ok = offsetPage(c)
	}
	if !ok {
		return
	}
	limit := f.Limit
	f.Limit++
	found, err := d.Suggestions.List(c.Request.Context(), userOf(c), f)
	if err != nil {
		d.fail(c, err)
		return
	}
	found, next := cutPage(found, limit, func(s strategy.Suggestion) uuid.UUID { return s.ID })
	if next != "" && order != newest {
		next = strconv.Itoa(f.Offset + limit)
	}
	c.JSON(http.StatusOK, list[suggestionView]{Items: mapped(found, viewSuggestion), NextCursor: next})
}

func (d API) getSuggestion(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	found, err := d.Suggestions.Find(c.Request.Context(), userOf(c), id)
	if err != nil {
		d.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, viewSuggestion(found))
}

func (d API) ignoreSuggestion(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	if err := d.IgnoreSuggestion.Execute(c.Request.Context(), userOf(c), id, originOf(c)); err != nil {
		d.fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// tradeEntry has either the net price per unit or the legs.
type tradeEntry struct {
	Quantity int64           `json:"quantity" validate:"min=1,max=100000000"`
	Price    *float64        `json:"price" validate:"required_without=Legs,omitnil,min=-1000000,max=1000000"`
	Day      string          `json:"day" validate:"required,datetime=2006-01-02"`
	Notes    string          `json:"notes" validate:"max=1000"`
	Legs     []legEntryInput `json:"legs" validate:"omitempty,min=1,max=8,dive"`
}

type legEntryInput struct {
	Ticker   string   `json:"ticker" validate:"min=4,max=12,alphanum,uppercase"`
	Side     string   `json:"side" validate:"oneof=buy sell"`
	Quantity int64    `json:"quantity" validate:"min=1,max=100000000"`
	Price    *float64 `json:"price" validate:"required,min=0,max=1000000"`
}

// tradeAdjustment corrects an open trade: legs for a trade with legs, and
// the net price for one without.
type tradeAdjustment struct {
	Quantity int64           `json:"quantity" validate:"min=1,max=100000000"`
	Price    *float64        `json:"price" validate:"required_without=Legs,omitnil,min=-1000000,max=1000000"`
	Day      string          `json:"day" validate:"required,datetime=2006-01-02"`
	Notes    string          `json:"notes" validate:"max=1000"`
	Legs     []legAdjustment `json:"legs" validate:"omitempty,min=1,max=8,dive"`
}

type legAdjustment struct {
	Quantity int64    `json:"quantity" validate:"min=1,max=100000000"`
	Price    *float64 `json:"price" validate:"required,min=0,max=1000000"`
}

// legExitInput closes a leg at a price, or as expired worthless.
type legExitInput struct {
	Price  *float64 `json:"price" validate:"required_without=Dust,omitnil,min=0,max=1000000"`
	Day    string   `json:"day" validate:"required_without=Dust,omitempty,datetime=2006-01-02"`
	Dust   bool     `json:"dust"`
	Reason string   `json:"reason" validate:"omitempty,oneof=target stop expiry manual"`
}

type tradeExit struct {
	Price  *float64 `json:"price" validate:"required,min=-1000000,max=1000000"`
	Day    string   `json:"day" validate:"required,datetime=2006-01-02"`
	Reason string   `json:"reason" validate:"oneof=target stop expiry manual"`
}

type tradeView struct {
	ID           uuid.UUID `json:"id"`
	URI          string    `json:"uri"`
	SuggestionID uuid.UUID `json:"suggestion_id"`
	Underlying   string    `json:"underlying"`
	Structure    string    `json:"structure"`
	Expiry       string    `json:"expiry"`
	Quantity     int64     `json:"quantity"`
	EntryPrice   float64   `json:"entry_price"`
	OpenedOn     string    `json:"opened_on"`
	ExitPrice    *float64  `json:"exit_price,omitempty"`
	ClosedOn     string    `json:"closed_on,omitempty"`
	ExitReason   string    `json:"exit_reason,omitempty"`
	Profit       *float64  `json:"profit,omitempty"`
	Notes        string    `json:"notes"`
	CreatedAt    time.Time `json:"created_at"`
	// Legs and the profits are set for trades entered leg by leg.
	Legs           []tradeLegView `json:"legs,omitempty"`
	RealisedProfit *float64       `json:"realised_profit,omitempty"`
	OpenProfit     *float64       `json:"open_profit,omitempty"`
	Plan           *tradePlanView `json:"plan,omitempty"`
}

type tradePlanView struct {
	StopLoss   *float64  `json:"stop_loss,omitempty"`
	TakeProfit *float64  `json:"take_profit,omitempty"`
	ManageAt   *float64  `json:"manage_at,omitempty"`
	ManageFrom *float64  `json:"manage_from,omitempty"`
	UpdatedAt  time.Time `json:"updated_at"`
}

type tradePlan struct {
	StopLoss   *float64 `json:"stop_loss" validate:"omitempty,gt=0,lte=1000000000"`
	TakeProfit *float64 `json:"take_profit" validate:"omitempty,gt=0,lte=1000000000"`
	ManageAt   *float64 `json:"manage_at" validate:"omitempty,gt=0,lte=1000000"`
}

type tradeLegView struct {
	Position   int      `json:"position"`
	Side       string   `json:"side"`
	Instrument string   `json:"instrument"`
	Ticker     string   `json:"ticker"`
	Strike     *float64 `json:"strike,omitempty"`
	Expiry     string   `json:"expiry"`
	Quantity   int64    `json:"quantity"`
	EntryPrice float64  `json:"entry_price"`
	ExitPrice  *float64 `json:"exit_price,omitempty"`
	ExitDay    string   `json:"exit_day,omitempty"`
	Dust       bool     `json:"dust"`
	LastPrice  *float64 `json:"last_price,omitempty"`
	LastDay    string   `json:"last_day,omitempty"`
}

type resultView struct {
	Structure string  `json:"structure"`
	Trades    int     `json:"trades"`
	Wins      int     `json:"wins"`
	Profit    float64 `json:"profit"`
}

type summaryView struct {
	Executed int          `json:"executed"`
	Ignored  int          `json:"ignored"`
	Results  []resultView `json:"results"`
}

// viewMarked adds the legs with their last closes.
func viewMarked(m appjournal.Marked) tradeView {
	view := viewTrade(m.Trade)
	if len(m.Legs) == 0 {
		return view
	}
	for _, l := range m.Legs {
		lv := tradeLegView{Position: l.Position, Side: string(l.Side), Instrument: string(l.Instrument), Ticker: l.Ticker,
			Expiry: formatDate(l.Expiry), Quantity: l.Quantity, EntryPrice: l.Entry.Reais()}
		if l.Instrument != strategy.Stock {
			lv.Strike = &l.Strike
		}
		if l.Exit != nil {
			lv.ExitPrice, lv.ExitDay, lv.Dust = new(l.Exit.Price.Reais()), formatDate(l.Exit.Day), l.Exit.Dust
		} else if mark, ok := m.Marks[l.Contract()]; ok {
			lv.LastPrice, lv.LastDay = new(mark.Price.Reais()), formatDate(mark.Day)
		}
		view.Legs = append(view.Legs, lv)
	}
	value := m.Value(m.Marks)
	view.RealisedProfit = new(value.Realised.Reais())
	if value.Open != nil {
		view.OpenProfit = new(value.Open.Reais())
	}
	return view
}

func viewTrade(t journal.Trade) tradeView {
	view := tradeView{ID: t.ID, URI: t.URI(), SuggestionID: t.SuggestionID, Underlying: t.Underlying, Structure: string(t.Structure),
		Expiry: formatDate(t.ExpiresOn), Quantity: t.Quantity, EntryPrice: t.EntryPrice, OpenedOn: formatDate(t.OpenedOn), Notes: t.Notes, CreatedAt: t.CreatedAt}
	if profit, closed := t.Profit(); closed {
		view.ExitPrice, view.ClosedOn, view.ExitReason, view.Profit = &t.Exit.Price, formatDate(t.Exit.Day), string(t.Exit.Reason), &profit
	}
	if p := t.Plan; p != nil {
		view.Plan = &tradePlanView{StopLoss: p.StopLoss, TakeProfit: p.TakeProfit, ManageAt: p.ManageAt, ManageFrom: p.ManageFrom, UpdatedAt: p.UpdatedAt}
	}
	return view
}

func (d API) planTrade(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	var body tradePlan
	if !decode(c, &body) {
		return
	}
	in := journal.PlanInput{StopLoss: body.StopLoss, TakeProfit: body.TakeProfit, ManageAt: body.ManageAt}
	trade, err := d.PlanTrade.Execute(c.Request.Context(), appjournal.PlanTradeInput{User: userOf(c), TradeID: id, Plan: in, Origin: originOf(c)})
	if err != nil {
		d.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, viewMarked(appjournal.Marked{Trade: trade}))
}

func (d API) openTrade(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	var body tradeEntry
	if !decode(c, &body) {
		return
	}
	day, _ := time.Parse(time.DateOnly, body.Day) // decode has checked it
	entry := journal.Entry{Quantity: body.Quantity, Day: day, Notes: body.Notes}
	if body.Price != nil {
		entry.Price = *body.Price
	}
	for _, l := range body.Legs {
		price, _ := journal.PriceOf(*l.Price) // decode has checked it
		entry.Legs = append(entry.Legs, journal.LegEntry{Ticker: l.Ticker, Side: strategy.Side(l.Side), Quantity: l.Quantity, Price: price})
	}
	trade, err := d.OpenTrade.Execute(c.Request.Context(), appjournal.OpenTradeInput{User: userOf(c), SuggestionID: id, Origin: originOf(c), Entry: entry})
	if err != nil {
		d.fail(c, err)
		return
	}
	c.JSON(http.StatusCreated, viewMarked(appjournal.Marked{Trade: trade}))
}

func (d API) adjustTrade(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	var body tradeAdjustment
	if !decode(c, &body) {
		return
	}
	day, _ := time.Parse(time.DateOnly, body.Day) // decode has checked it
	a := journal.Adjustment{Quantity: body.Quantity, Day: day, Notes: body.Notes}
	if body.Price != nil {
		a.Price = *body.Price
	}
	for _, l := range body.Legs {
		price, _ := journal.PriceOf(*l.Price) // decode has checked it
		a.Legs = append(a.Legs, journal.LegAdjustment{Quantity: l.Quantity, Price: price})
	}
	trade, err := d.AdjustTrade.Execute(c.Request.Context(), appjournal.AdjustTradeInput{User: userOf(c), TradeID: id, Adjustment: a, Origin: originOf(c)})
	if err != nil {
		d.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, viewMarked(appjournal.Marked{Trade: trade}))
}

// pathLeg reads the trade and the position of its leg.
func pathLeg(c *gin.Context) (uuid.UUID, int, bool) {
	id, ok := pathID(c)
	if !ok {
		return uuid.Nil, 0, false
	}
	position, err := strconv.Atoi(c.Param("position"))
	if err != nil || position < 1 || position > 8 {
		invalidParameter(c, "position")
		return uuid.Nil, 0, false
	}
	return id, position, true
}

func (d API) closeLeg(c *gin.Context) {
	id, position, ok := pathLeg(c)
	if !ok {
		return
	}
	var body legExitInput
	if !decode(c, &body) {
		return
	}
	input := appjournal.CloseLegInput{User: userOf(c), TradeID: id, Position: position, Origin: originOf(c),
		Exit: journal.LegExit{Dust: body.Dust}, Reason: journal.Reason(body.Reason)}
	if input.Reason == "" {
		input.Reason = journal.Manual
	}
	if body.Dust {
		input.Reason = journal.Expiry
	} else {
		input.Exit.Price, _ = journal.PriceOf(*body.Price)      // decode has checked it
		input.Exit.Day, _ = time.Parse(time.DateOnly, body.Day) // decode has checked it
	}
	trade, err := d.CloseLeg.Execute(c.Request.Context(), input)
	if err != nil {
		d.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, viewMarked(appjournal.Marked{Trade: trade}))
}

func (d API) reopenLeg(c *gin.Context) {
	id, position, ok := pathLeg(c)
	if !ok {
		return
	}
	trade, err := d.ReopenLeg.Execute(c.Request.Context(), appjournal.ReopenLegInput{User: userOf(c), TradeID: id, Position: position, Origin: originOf(c)})
	if err != nil {
		d.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, viewMarked(appjournal.Marked{Trade: trade}))
}

func (d API) closeTrade(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	var body tradeExit
	if !decode(c, &body) {
		return
	}
	day, _ := time.Parse(time.DateOnly, body.Day) // decode has checked it
	trade, err := d.CloseTrade.Execute(c.Request.Context(), appjournal.CloseTradeInput{User: userOf(c), TradeID: id, Origin: originOf(c),
		Exit: journal.Exit{Price: *body.Price, Day: day, Reason: journal.Reason(body.Reason)}})
	if err != nil {
		d.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, viewMarked(appjournal.Marked{Trade: trade}))
}

func (d API) listTrades(c *gin.Context) {
	state, ok := queryOption(c, "state", "open", "closed")
	if !ok {
		return
	}
	before, limit, ok := idPage(c)
	if !ok {
		return
	}
	filter := journal.Filter{Before: before, Limit: limit + 1}
	if state != "" {
		filter.Closed = new(state == "closed")
	}
	found, err := d.Trades.List(c.Request.Context(), userOf(c), filter)
	if err != nil {
		d.fail(c, err)
		return
	}
	found, next := cutPage(found, limit, func(t appjournal.Marked) uuid.UUID { return t.ID })
	c.JSON(http.StatusOK, list[tradeView]{Items: mapped(found, viewMarked), NextCursor: next})
}

func (d API) getTrade(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	found, err := d.Trades.Find(c.Request.Context(), userOf(c), id)
	if err != nil {
		d.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, viewMarked(found))
}

func (d API) summariseTrades(c *gin.Context) {
	found, err := d.Trades.Summary(c.Request.Context(), userOf(c))
	if err != nil {
		d.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, summaryView{Executed: found.Executed, Ignored: found.Ignored,
		Results: mapped(found.Results, func(r journal.Result) resultView { return resultView{string(r.Structure), r.Trades, r.Wins, r.Profit} })})
}

type strategyOrder struct {
	Side     string `json:"side" validate:"oneof=buy sell"`
	Ticker   string `json:"ticker" validate:"min=5,max=12,alphanum,uppercase"`
	Quantity int    `json:"quantity" validate:"min=1,max=100000000"`
}

type strategyRequest struct {
	Legs []strategyOrder `json:"legs" validate:"min=1,max=4,dive"`
}

type evaluationView struct {
	Underlying      string       `json:"underlying"`
	Date            string       `json:"date"`
	Spot            float64      `json:"spot"`
	Expiry          string       `json:"expiry"`
	Sessions        int          `json:"sessions_to_expiry"`
	Legs            []legView    `json:"legs"`
	Cost            float64      `json:"cost"`
	MaxProfit       *float64     `json:"max_profit,omitempty"`
	MaxLoss         *float64     `json:"max_loss,omitempty"`
	Breakevens      []float64    `json:"breakevens"`
	Greeks          *greeksView  `json:"greeks,omitempty"`
	ProbTheoretical *float64     `json:"prob_theoretical,omitempty"`
	Returns         *returnsView `json:"returns,omitempty"`
}

func (d API) evaluateStrategy(c *gin.Context) {
	ticker, ok := pathTicker(c)
	if !ok {
		return
	}
	var body strategyRequest
	if !decode(c, &body) {
		return
	}
	e, err := d.EvaluateStrategy.Execute(c.Request.Context(), appstrategy.EvaluateInput{User: userOf(c), Ticker: ticker, Orders: body.orders()})
	if err != nil {
		d.fail(c, err)
		return
	}
	view := evaluationView{Underlying: e.Ticker, Date: formatDate(e.Date), Spot: e.Spot, Expiry: formatDate(e.Expiry), Sessions: e.Sessions,
		Legs: viewLegs(e.Legs), Cost: e.Cost, MaxProfit: e.MaxProfit, MaxLoss: e.MaxLoss, Breakevens: e.Breakevens, ProbTheoretical: e.Probability,
		Returns: viewReturns(e.Returns)}
	if view.Breakevens == nil {
		view.Breakevens = []float64{}
	}
	if g := e.Greeks; g != nil {
		view.Greeks = &greeksView{g.Delta, g.Gamma, g.Theta, g.Vega}
	}
	c.JSON(http.StatusOK, view)
}

type symbolPointView struct {
	Date  string  `json:"date"`
	Value float64 `json:"value"`
	Spot  float64 `json:"spot"`
}

type strategyHistoryView struct {
	Underlying string            `json:"underlying"`
	Units      int               `json:"units"`
	Legs       []legView         `json:"legs"`
	Points     []symbolPointView `json:"points"`
}

func (d API) strategyHistory(c *gin.Context) {
	ticker, ok := pathTicker(c)
	if !ok {
		return
	}
	var body strategyRequest
	if !decode(c, &body) {
		return
	}
	s, err := d.StrategyHistory.Execute(c.Request.Context(), appstrategy.EvaluateInput{User: userOf(c), Ticker: ticker, Orders: body.orders()})
	if err != nil {
		d.fail(c, err)
		return
	}
	points := make([]symbolPointView, len(s.Points))
	for i, p := range s.Points {
		points[i] = symbolPointView{Date: formatDate(p.Date), Value: p.Value, Spot: p.Spot}
	}
	c.JSON(http.StatusOK, strategyHistoryView{Underlying: s.Ticker, Units: s.Units, Legs: viewLegs(s.Legs), Points: points})
}

func (r strategyRequest) orders() []strategy.Order {
	orders := make([]strategy.Order, len(r.Legs))
	for i, l := range r.Legs {
		orders[i] = strategy.Order{Side: strategy.Side(l.Side), Ticker: l.Ticker, Quantity: l.Quantity}
	}
	return orders
}

type savedView struct {
	Suggestion suggestionView `json:"suggestion"`
	Units      int            `json:"units"`
}

func (d API) saveStrategy(c *gin.Context) {
	ticker, ok := pathTicker(c)
	if !ok {
		return
	}
	var body strategyRequest
	if !decode(c, &body) {
		return
	}
	saved, err := d.SaveStrategy.Execute(c.Request.Context(), appstrategy.SaveInput{User: userOf(c), Ticker: ticker, Orders: body.orders(), Origin: originOf(c)})
	if err != nil {
		d.fail(c, err)
		return
	}
	c.JSON(http.StatusCreated, savedView{Suggestion: viewSuggestion(saved.Suggestion), Units: saved.Units})
}
