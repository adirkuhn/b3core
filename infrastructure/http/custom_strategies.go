package httpapi

import (
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	appstrategy "github.com/adirkuhn/b3core/application/strategy"
	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/domain/strategy"
)

type legTemplateBody struct {
	Side       string   `json:"side" validate:"oneof=buy sell"`
	Instrument string   `json:"instrument" validate:"oneof=call put stock"`
	Ratio      int      `json:"ratio" validate:"gte=1,lte=10"`
	Strike     string   `json:"strike,omitempty" validate:"omitempty,oneof=delta distance atm from_leg"`
	Value      *float64 `json:"value,omitempty" validate:"omitempty,gte=-0.5,lte=0.99"`
	From       *int     `json:"from,omitempty" validate:"omitempty,gte=0,lte=3"`
	Later      bool     `json:"later,omitempty"`
}

type windowBody struct {
	Nearest  int `json:"nearest" validate:"gte=1,lte=250"`
	Typical  int `json:"typical" validate:"gte=1,lte=250"`
	Farthest int `json:"farthest" validate:"gte=1,lte=250"`
}

type templateBody struct {
	Legs          []legTemplateBody `json:"legs" validate:"required,min=1,max=4,dive"`
	Regimes       []string          `json:"regimes,omitempty" validate:"max=5,dive,oneof=uptrend downtrend range bullish_reversal bearish_reversal"`
	Brackets      []string          `json:"iv_brackets,omitempty" validate:"max=3,dive,oneof=low middle high"`
	Direction     string            `json:"direction,omitempty" validate:"omitempty,oneof=bullish bearish"`
	BeforeResults bool              `json:"before_results,omitempty"`
	Expiry        *windowBody       `json:"expiry" validate:"required"`
	LaterExpiry   *windowBody       `json:"later_expiry,omitempty"`
	TakeProfit    float64           `json:"take_profit,omitempty" validate:"gte=0,lte=1"`
	StopLoss      float64           `json:"stop_loss,omitempty" validate:"gte=0,lte=1"`
	ExitSessions  int               `json:"exit_sessions,omitempty" validate:"gte=0,lte=60"`
}

func (b templateBody) template() strategy.Template {
	t := strategy.Template{Direction: chart.Direction(b.Direction), BeforeResults: b.BeforeResults, Expiry: strategy.Window(*b.Expiry),
		TakeProfit: b.TakeProfit, StopLoss: b.StopLoss, ExitSessions: b.ExitSessions}
	for _, l := range b.Legs {
		leg := strategy.LegTemplate{Side: strategy.Side(l.Side), Instrument: strategy.Instrument(l.Instrument), Ratio: l.Ratio,
			Strike: strategy.StrikeRule(l.Strike), Later: l.Later}
		if l.Value != nil {
			leg.Value = *l.Value
		}
		if l.From != nil {
			leg.From = *l.From
		}
		t.Legs = append(t.Legs, leg)
	}
	for _, r := range b.Regimes {
		t.Regimes = append(t.Regimes, chart.Regime(r))
	}
	for _, x := range b.Brackets {
		t.Brackets = append(t.Brackets, strategy.Bracket(x))
	}
	if b.LaterExpiry != nil {
		t.LaterExpiry = strategy.Window(*b.LaterExpiry)
	}
	return t
}

type customStrategyBody struct {
	Name        string        `json:"name" validate:"min=3,max=60"`
	Description string        `json:"description,omitempty" validate:"max=500"`
	Enabled     *bool         `json:"enabled" validate:"required"`
	Template    *templateBody `json:"template" validate:"required"`
}

func (b customStrategyBody) input(origin events.Origin) appstrategy.CustomStrategyInput {
	return appstrategy.CustomStrategyInput{Name: b.Name, Description: b.Description, Enabled: *b.Enabled, Template: b.Template.template(),
		Origin: origin}
}

type windowView = windowBody

type legTemplateView struct {
	Side       string   `json:"side"`
	Instrument string   `json:"instrument"`
	Ratio      int      `json:"ratio"`
	Strike     string   `json:"strike,omitempty"`
	Value      *float64 `json:"value,omitempty"`
	From       *int     `json:"from,omitempty"`
	Later      bool     `json:"later,omitempty"`
}

type templateView struct {
	Legs          []legTemplateView `json:"legs"`
	Regimes       []string          `json:"regimes,omitempty"`
	Brackets      []string          `json:"iv_brackets,omitempty"`
	Direction     string            `json:"direction,omitempty"`
	BeforeResults bool              `json:"before_results,omitempty"`
	Expiry        windowView        `json:"expiry"`
	LaterExpiry   *windowView       `json:"later_expiry,omitempty"`
	TakeProfit    float64           `json:"take_profit,omitempty"`
	StopLoss      float64           `json:"stop_loss,omitempty"`
	ExitSessions  int               `json:"exit_sessions,omitempty"`
}

func viewTemplate(t strategy.Template) templateView {
	v := templateView{Legs: []legTemplateView{}, Direction: string(t.Direction), BeforeResults: t.BeforeResults, Expiry: windowView(t.Expiry),
		TakeProfit: t.TakeProfit, StopLoss: t.StopLoss, ExitSessions: t.ExitSessions}
	for _, l := range t.Legs {
		lv := legTemplateView{Side: string(l.Side), Instrument: string(l.Instrument), Ratio: l.Ratio, Strike: string(l.Strike), Later: l.Later}
		if l.Strike != "" && l.Strike != strategy.AtTheMoney {
			lv.Value = new(l.Value)
		}
		if l.Strike == strategy.FromLeg {
			lv.From = new(l.From)
		}
		v.Legs = append(v.Legs, lv)
	}
	for _, r := range t.Regimes {
		v.Regimes = append(v.Regimes, string(r))
	}
	for _, b := range t.Brackets {
		v.Brackets = append(v.Brackets, string(b))
	}
	if t.LaterExpiry != (strategy.Window{}) {
		v.LaterExpiry = new(windowView(t.LaterExpiry))
	}
	return v
}

type customStrategyView struct {
	ID          string       `json:"id"`
	URI         string       `json:"uri"`
	Name        string       `json:"name"`
	Description string       `json:"description"`
	Template    templateView `json:"template"`
	CreatedAt   string       `json:"created_at"`
	UpdatedAt   string       `json:"updated_at"`
}

func viewCustomStrategy(c *strategy.CustomStrategy) *customStrategyView {
	if c == nil {
		return nil
	}
	return &customStrategyView{ID: c.ID.String(), URI: events.CustomStrategyURI(c.ID), Name: c.Name, Description: c.Description,
		Template: viewTemplate(c.Template), CreatedAt: c.CreatedAt.UTC().Format(time.RFC3339), UpdatedAt: c.UpdatedAt.UTC().Format(time.RFC3339)}
}

func viewBuilt(c strategy.CustomStrategy) catalogStrategyView {
	return viewCatalogStrategy(appstrategy.CatalogEntry{Descriptor: strategy.Descriptor{Structure: c.Key, Family: strategy.Built},
		Config: strategy.Config{Structure: c.Key, Enabled: c.Enabled}, Configured: true, Custom: &c})
}

// invalidCustom answers a template that breaks a rule, naming its field.
func invalidCustom(c *gin.Context, err error) bool {
	var invalid *strategy.InvalidCustomError
	if !errors.As(err, &invalid) {
		return false
	}
	field := invalid.Field
	if strings.HasPrefix(field, "legs") || !slices.Contains([]string{"key", "name", "description"}, field) {
		field = "template." + field
	}
	abort(c, http.StatusBadRequest, "VALIDATION_FAILED", fieldError{field, "INVALID_VALUE"})
	return true
}

func (d Admin) createCustomStrategy(c *gin.Context) {
	var body customStrategyBody
	if !decode(c, &body) {
		return
	}
	built, err := d.CreateCustomStrategy.Execute(c.Request.Context(), body.input(originOf(c)))
	if invalidCustom(c, err) {
		return
	}
	if err != nil {
		d.fail(c, err)
		return
	}
	c.JSON(http.StatusCreated, viewBuilt(built))
}

func (d Admin) changeCustomStrategy(c *gin.Context) {
	var body customStrategyBody
	if !decode(c, &body) {
		return
	}
	changed, err := d.ChangeCustomStrategy.Execute(c.Request.Context(), strategy.Structure(c.Param("strategy")), body.input(originOf(c)))
	if invalidCustom(c, err) {
		return
	}
	if err != nil {
		d.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, viewBuilt(changed))
}

func (d Admin) deleteCustomStrategy(c *gin.Context) {
	d.finish(c, d.DeleteCustomStrategy.Execute(c.Request.Context(), strategy.Structure(c.Param("strategy")), originOf(c)))
}

type strategyNameView struct {
	Structure   string `json:"structure"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

func (d API) listCustomStrategyNames(c *gin.Context) {
	found, err := d.StrategyCatalog.List(c.Request.Context())
	if err != nil {
		d.fail(c, err)
		return
	}
	items := []strategyNameView{}
	for _, e := range found {
		if e.Custom != nil {
			items = append(items, strategyNameView{Structure: string(e.Structure), Name: e.Custom.Name, Description: e.Custom.Description})
		}
	}
	c.JSON(http.StatusOK, list[strategyNameView]{Items: items})
}

type previewRequest struct {
	Ticker   string        `json:"ticker" validate:"required,max=12"`
	Template *templateBody `json:"template" validate:"required"`
}

type previewView struct {
	Underlying string           `json:"underlying"`
	Date       string           `json:"date"`
	Regime     string           `json:"regime,omitempty"`
	Bracket    string           `json:"iv_bracket,omitempty"`
	Called     bool             `json:"called"`
	Reasons    []string         `json:"reasons"`
	Ideas      []marketIdeaView `json:"ideas"`
}

// previewLimit is how many previews an admin may ask for a minute: each runs
// the engine on an asset.
const previewLimit = 20

func (d API) previewCustomStrategy(c *gin.Context) {
	var body previewRequest
	if !decode(c, &body) {
		return
	}
	ticker := strings.ToUpper(body.Ticker)
	if !tickerPattern.MatchString(ticker) {
		abort(c, http.StatusBadRequest, "VALIDATION_FAILED", fieldError{"ticker", "INVALID_VALUE"})
		return
	}
	if _, reset, ok := d.Limiter.Take("strategy preview of "+userOf(c).UserID.String(), previewLimit); !ok {
		refuseBusy(c, reset)
		return
	}
	got, err := d.PreviewStrategy.Execute(c.Request.Context(), appstrategy.PreviewInput{User: userOf(c), Ticker: ticker,
		Template: body.Template.template()})
	if invalidCustom(c, err) {
		return
	}
	if err != nil {
		d.fail(c, err)
		return
	}
	v := previewView{Underlying: ticker, Date: formatDate(got.Date), Regime: string(got.Key.Regime), Bracket: string(got.Key.Bracket),
		Called: got.Called, Reasons: []string{}, Ideas: []marketIdeaView{}}
	for _, r := range got.Reasons {
		v.Reasons = append(v.Reasons, string(r))
	}
	// The best expiry is the one shown, as on the Ideas page.
	for _, idea := range got.Ideas[:min(1, len(got.Ideas))] {
		v.Ideas = append(v.Ideas, viewMarketIdea(strategy.Scenario{Key: got.Key, Date: got.Date, Idea: &idea}))
	}
	c.JSON(http.StatusOK, v)
}
