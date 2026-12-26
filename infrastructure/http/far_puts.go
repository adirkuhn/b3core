package httpapi

import (
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	appstrategy "github.com/adirkuhn/b3core/application/strategy"
	"github.com/adirkuhn/b3core/domain/strategy"
)

type stressView struct {
	Fall   float64 `json:"fall"`
	Profit float64 `json:"profit"`
}

type farPutView struct {
	Ticker     string       `json:"ticker"`
	Expiry     string       `json:"expiry"`
	Sessions   int          `json:"sessions"`
	Strike     float64      `json:"strike"`
	Premium    float64      `json:"premium"`
	Bid        *float64     `json:"bid,omitempty"`
	Ask        *float64     `json:"ask,omitempty"`
	Delta      float64      `json:"delta"`
	Volatility float64      `json:"volatility"`
	Exercise   float64      `json:"exercise"`
	Distance   float64      `json:"distance"`
	Breakeven  float64      `json:"breakeven"`
	Return     float64      `json:"return"`
	PerYear    *float64     `json:"per_year,omitempty"`
	CDIShare   float64      `json:"cdi_share"`
	BelowCDI   bool         `json:"below_cdi"`
	Stress     []stressView `json:"stress"`
	Trades     int          `json:"trades"`
	Volume     float64      `json:"volume"`
}

type farPutsView struct {
	Ticker     string       `json:"ticker"`
	Date       string       `json:"date"`
	Spot       float64      `json:"spot"`
	Selic      float64      `json:"selic"`
	Items      []farPutView `json:"items"`
	Total      int          `json:"total"`
	NextCursor string       `json:"next_cursor,omitempty"`
}

func viewFarPut(c strategy.FarPut) farPutView {
	o := c.Option
	return farPutView{Ticker: o.Ticker, Expiry: formatDate(o.Expiry), Sessions: c.Sessions, Strike: o.Strike, Premium: o.Close,
		Bid: o.Bid, Ask: o.Ask, Delta: c.Delta, Volatility: c.Volatility, Exercise: c.Exercise, Distance: c.Distance,
		Breakeven: c.Breakeven, Return: c.Returns.Max, PerYear: c.Returns.PerYear, CDIShare: c.Returns.CDIShare,
		BelowCDI: c.BelowCDI, Stress: mapped(c.Stress, func(s strategy.Stress) stressView { return stressView(s) }),
		Trades: o.Trades, Volume: o.Volume}
}

func (d API) listFarPuts(c *gin.Context) {
	ticker, ok := pathTicker(c)
	if !ok {
		return
	}
	sort, ok := queryOption(c, "sort", string(appstrategy.FarByChance), string(appstrategy.FarByPerYear), string(appstrategy.FarByReturn),
		string(appstrategy.FarByDistance), string(appstrategy.FarByLiquidity), string(appstrategy.FarByExpiry))
	if !ok {
		return
	}
	minReturn, ok := queryNumber(c, "min_return", 0, 1)
	if !ok {
		return
	}
	input := appstrategy.FarPutsInput{User: userOf(c), Ticker: ticker, Sort: appstrategy.FarSort(sort), MinReturn: minReturn}
	if text := c.Query("expiry"); text != "" {
		expiry, err := time.Parse(time.DateOnly, text)
		if err != nil {
			invalidParameter(c, "expiry")
			return
		}
		input.Expiry = &expiry
	}
	limit, ok := pageSize(c)
	if !ok {
		return
	}
	offset := 0
	if cursor := c.Query("cursor"); cursor != "" {
		n, err := strconv.Atoi(cursor)
		if err != nil || n < 0 || n > 100_000 {
			invalidParameter(c, "cursor")
			return
		}
		offset = n
	}
	list, err := d.FarPuts.Execute(c.Request.Context(), input)
	if err != nil {
		d.fail(c, err)
		return
	}
	all := list.Candidates
	page := all[min(offset, len(all)):min(offset+limit, len(all))]
	view := farPutsView{Ticker: list.Ticker, Date: formatDate(list.Date), Spot: list.Spot, Selic: list.Selic,
		Items: mapped(page, viewFarPut), Total: len(all)}
	if offset+limit < len(all) {
		view.NextCursor = strconv.Itoa(offset + limit)
	}
	c.JSON(http.StatusOK, view)
}
