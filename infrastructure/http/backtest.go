package httpapi

import (
	"net/http"

	"github.com/gin-gonic/gin"

	appstrategy "github.com/adirkuhn/b3core/application/strategy"
	"github.com/adirkuhn/b3core/domain/strategy"
)

type settlementView struct {
	Date        string   `json:"date"`
	Value       float64  `json:"value"`
	Profit      float64  `json:"profit"`
	ProfitShare *float64 `json:"profit_share,omitempty"`
}

type backtestExitView struct {
	settlementView
	Reason string `json:"reason"`
}

type backtestIdeaView struct {
	Structure string            `json:"structure"`
	Expiry    string            `json:"expiry"`
	Legs      []legView         `json:"legs"`
	Cost      float64           `json:"cost"`
	MaxProfit *float64          `json:"max_profit,omitempty"`
	MaxLoss   *float64          `json:"max_loss,omitempty"`
	Levels    levelsView        `json:"levels"`
	Plan      *planView         `json:"plan,omitempty"`
	Capital   *float64          `json:"capital,omitempty"`
	Exit      backtestExitView  `json:"exit"`
	Hold      *settlementView   `json:"hold,omitempty"`
	Series    []symbolPointView `json:"series"`
}

type backtestView struct {
	Underlying string             `json:"underlying"`
	Date       string             `json:"date"`
	Spot       float64            `json:"spot"`
	Until      string             `json:"until,omitempty"`
	Ideas      []backtestIdeaView `json:"ideas"`
}

func (d API) backtest(c *gin.Context) {
	ticker, ok := pathTicker(c)
	if !ok {
		return
	}
	date, ok := parseDate(c.Query("date"))
	if !ok {
		invalidParameter(c, "date")
		return
	}
	found, err := d.Backtest.Execute(c.Request.Context(), appstrategy.BacktestInput{User: userOf(c), Ticker: ticker, Date: date})
	if err != nil {
		d.fail(c, err)
		return
	}
	view := backtestView{Underlying: found.Ticker, Date: formatDate(found.Date), Spot: found.Spot, Ideas: mapped(found.Ideas, viewTested)}
	if found.Until != nil {
		view.Until = formatDate(*found.Until)
	}
	c.JSON(http.StatusOK, view)
}

func viewTested(t appstrategy.Tested) backtestIdeaView {
	idea, run := t.Idea, t.Run
	settled := func(s strategy.Settlement) settlementView {
		v := settlementView{Date: formatDate(s.Date), Value: s.Value, Profit: s.Profit}
		if run.Capital != nil {
			v.ProfitShare = new(s.Profit / *run.Capital)
		}
		return v
	}
	view := backtestIdeaView{Structure: string(idea.Structure), Expiry: formatDate(idea.Expiry), Legs: viewLegs(idea.Legs),
		Cost: idea.Legs.Cost(), Levels: levelsView(idea.Levels), Plan: viewPlan(idea.Plan), Capital: run.Capital,
		Exit: backtestExitView{settlementView: settled(run.Exit.Settlement), Reason: string(run.Exit.Reason)},
		Series: mapped(run.Series, func(p strategy.SymbolPoint) symbolPointView {
			return symbolPointView{Date: formatDate(p.Date), Value: p.Value, Spot: p.Spot}
		})}
	if loss, limited := idea.Legs.MaxLoss(); limited {
		view.MaxLoss = &loss
	}
	if profit, limited := idea.Legs.MaxProfit(); limited {
		view.MaxProfit = &profit
	}
	if run.Hold != nil {
		view.Hold = new(settled(*run.Hold))
	}
	return view
}
