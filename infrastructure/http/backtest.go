package httpapi

import (
	"net/http"
	"slices"

	"github.com/gin-gonic/gin"

	appstrategy "github.com/adirkuhn/b3core/application/strategy"
	"github.com/adirkuhn/b3core/domain/strategy"
)

type settlementView struct {
	Date        string    `json:"date"`
	Value       float64   `json:"value"`
	Profit      float64   `json:"profit"`
	ProfitShare *float64  `json:"profit_share,omitempty"`
	Spot        float64   `json:"spot,omitempty"`
	LegPrices   []float64 `json:"leg_prices,omitempty"`
	// UntradedLegs is set only when some leg had no trade on that session.
	UntradedLegs []bool `json:"untraded_legs,omitempty"`
	// Dividends is the cash the shares received since the entry, in the value.
	Dividends float64 `json:"dividends,omitempty"`
}

type backtestExitView struct {
	settlementView
	Reason string `json:"reason"`
}

type backtestIdeaView struct {
	Structure string            `json:"structure"`
	Expiry    string            `json:"expiry"`
	Spot      float64           `json:"spot,omitempty"`
	Legs      []legView         `json:"legs"`
	Cost      float64           `json:"cost"`
	MaxProfit *float64          `json:"max_profit,omitempty"`
	MaxLoss   *float64          `json:"max_loss,omitempty"`
	Levels    levelsView        `json:"levels"`
	Plan      *planView         `json:"plan,omitempty"`
	Capital   *float64          `json:"capital,omitempty"`
	Exit      backtestExitView  `json:"exit"`
	Hold      *settlementView   `json:"hold,omitempty"`
	Fates     []string          `json:"fates,omitempty"`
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
		v := settlementView{Date: formatDate(s.Date), Value: s.Value, Profit: s.Profit, Spot: s.Spot, LegPrices: s.Legs, Dividends: s.Dividends}
		if slices.Contains(s.Untraded, true) {
			v.UntradedLegs = s.Untraded
		}
		if run.Capital != nil {
			v.ProfitShare = new(s.Profit / *run.Capital)
		}
		return v
	}
	view := backtestIdeaView{Structure: string(idea.Structure), Expiry: formatDate(idea.Expiry), Spot: run.Entry, Legs: viewLegs(idea.Legs),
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
	for _, f := range run.Fates(idea.Legs) {
		view.Fates = append(view.Fates, string(f))
	}
	return view
}

// historyLimit is how many backtests over the history a user may ask for a
// minute: each runs the engine on up to 250 sessions.
const historyLimit = 6

type backtestRunView struct {
	Date    string           `json:"date"`
	Expiry  string           `json:"expiry"`
	Spot    float64          `json:"spot,omitempty"`
	Legs    []legView        `json:"legs"`
	Cost    float64          `json:"cost"`
	Capital *float64         `json:"capital,omitempty"`
	Exit    backtestExitView `json:"exit"`
	Hold    *settlementView  `json:"hold,omitempty"`
	Fates   []string         `json:"fates,omitempty"`
}

type holdTallyView struct {
	Runs          int      `json:"runs"`
	Wins          int      `json:"wins"`
	AverageReturn *float64 `json:"average_return,omitempty"`
}

type tallyView struct {
	Runs          int           `json:"runs"`
	Wins          int           `json:"wins"`
	Open          int           `json:"open"`
	Profit        float64       `json:"profit"`
	Returns       int           `json:"returns"`
	AverageReturn *float64      `json:"average_return,omitempty"`
	WorstReturn   *float64      `json:"worst_return,omitempty"`
	BestReturn    *float64      `json:"best_return,omitempty"`
	Hold          holdTallyView `json:"hold"`
}

type backtestHistoryView struct {
	Underlying string            `json:"underlying"`
	Structure  string            `json:"structure"`
	From       string            `json:"from,omitempty"`
	To         string            `json:"to,omitempty"`
	Step       int               `json:"step"`
	Sessions   int               `json:"sessions"`
	Runs       []backtestRunView `json:"runs"`
	Tally      tallyView         `json:"tally"`
}

func (d API) backtestHistory(c *gin.Context) {
	ticker, ok := pathTicker(c)
	if !ok {
		return
	}
	structure := strategy.Structure(c.Query("structure"))
	if !structurePattern.MatchString(string(structure)) || structure == strategy.Custom {
		invalidParameter(c, "structure")
		return
	}
	if _, reset, ok := d.Limiter.Take("backtest history of "+userOf(c).UserID.String(), historyLimit); !ok {
		refuseBusy(c, reset)
		return
	}
	found, err := d.BacktestHistory.Execute(c.Request.Context(), appstrategy.HistoryInput{User: userOf(c), Ticker: ticker, Structure: structure})
	if err != nil {
		d.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, viewHistory(found))
}

func viewHistory(h appstrategy.History) backtestHistoryView {
	t := h.Tally
	view := backtestHistoryView{Underlying: h.Ticker, Structure: string(h.Structure), Step: h.Step, Sessions: h.Sessions, Runs: []backtestRunView{},
		Tally: tallyView{Runs: t.Runs, Wins: t.Wins, Open: t.Open, Profit: t.Profit, Returns: t.Returns, AverageReturn: t.AverageReturn,
			WorstReturn: t.WorstReturn, BestReturn: t.BestReturn, Hold: holdTallyView(t.Hold)}}
	if h.From != nil {
		view.From, view.To = formatDate(*h.From), formatDate(*h.To)
	}
	// Newest first.
	for i := len(h.Entries) - 1; i >= 0; i-- {
		for _, tested := range h.Entries[i].Ideas {
			idea := viewTested(tested)
			view.Runs = append(view.Runs, backtestRunView{Date: formatDate(h.Entries[i].Date), Expiry: idea.Expiry, Spot: idea.Spot,
				Legs: idea.Legs, Cost: idea.Cost, Capital: idea.Capital, Exit: idea.Exit, Hold: idea.Hold, Fates: idea.Fates})
		}
	}
	return view
}
