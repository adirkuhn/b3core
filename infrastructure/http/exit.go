package httpapi

import (
	"math"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	appstrategy "github.com/adirkuhn/b3core/application/strategy"
	"github.com/adirkuhn/b3core/domain/strategy"
)

type exitLeg struct {
	Side       string   `json:"side" validate:"oneof=buy sell"`
	Instrument string   `json:"instrument" validate:"oneof=stock call put"`
	Strike     float64  `json:"strike" validate:"min=0,max=1000000"`
	Price      *float64 `json:"price" validate:"required,min=0,max=1000000"`
	Quantity   int      `json:"quantity" validate:"min=1,max=100000000"`
	Expiry     string   `json:"expiry" validate:"omitempty,datetime=2006-01-02"`
}

type exitRequest struct {
	Structure string    `json:"structure" validate:"required,max=40"`
	Spot      float64   `json:"spot" validate:"gt=0,max=1000000"`
	Date      string    `json:"date" validate:"required,datetime=2006-01-02"`
	Day       string    `json:"day" validate:"required,datetime=2006-01-02"`
	Expiry    string    `json:"expiry" validate:"required,datetime=2006-01-02"`
	Legs      []exitLeg `json:"legs" validate:"min=1,max=8,dive"`
}

func (r exitRequest) position() strategy.Position {
	legs := make(strategy.Position, len(r.Legs))
	for i, l := range r.Legs {
		legs[i] = strategy.Leg{Side: strategy.Side(l.Side), Instrument: strategy.Instrument(l.Instrument), Strike: l.Strike, Price: *l.Price, Quantity: l.Quantity}
		if l.Expiry != "" {
			legs[i].Later = &strategy.Later{Expiry: checkedDate(l.Expiry)}
		}
	}
	return legs
}

// checkedDate parses a date that decode has checked.
func checkedDate(text string) time.Time {
	day, _ := time.Parse(time.DateOnly, text)
	return day
}

type exitPointView struct {
	Price    float64   `json:"price"`
	Legs     []float64 `json:"legs"`
	Profit   float64   `json:"profit"`
	AtExpiry float64   `json:"profit_at_expiry"`
	Fees     float64   `json:"fees"`
}

type exitView struct {
	Days     []string        `json:"days"`
	Points   []exitPointView `json:"points"`
	Unpriced []int           `json:"unpriced"`
}

// shorter keeps six decimals, which is plenty for an estimate per unit.
func shorter(n float64) float64 { return math.Round(n*1e6) / 1e6 }

func (d API) simulateExit(c *gin.Context) {
	var body exitRequest
	if !decode(c, &body) {
		return
	}
	if !structurePattern.MatchString(body.Structure) {
		abort(c, http.StatusBadRequest, "VALIDATION_FAILED", fieldError{Field: "structure", Code: "INVALID_STRUCTURE"})
		return
	}
	got, err := d.SimulateExit.Execute(c.Request.Context(), appstrategy.SimulateExitInput{User: userOf(c), Structure: strategy.Structure(body.Structure),
		Legs: body.position(), Spot: body.Spot, From: checkedDate(body.Date), Day: checkedDate(body.Day), Expiry: checkedDate(body.Expiry)})
	if err != nil {
		d.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, exitView{Days: mapped(got.Days, formatDate), Unpriced: append([]int{}, got.Unpriced...),
		Points: mapped(got.Points, func(p strategy.ExitPoint) exitPointView {
			return exitPointView{Price: p.Price, Legs: mapped(p.Values, shorter), Profit: shorter(p.Profit), AtExpiry: shorter(p.AtExpiry), Fees: shorter(p.Fees)}
		})})
}
