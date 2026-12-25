package httpapi

import (
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	appstrategy "github.com/adirkuhn/b3core/application/strategy"
	"github.com/adirkuhn/b3core/domain/strategy"
)

type rateTradeView struct {
	Ticker     string   `json:"ticker"`
	Expiry     string   `json:"expiry"`
	Sessions   int      `json:"sessions"`
	Strike     float64  `json:"strike"`
	Premium    float64  `json:"premium"`
	Bid        *float64 `json:"bid,omitempty"`
	Ask        *float64 `json:"ask,omitempty"`
	Cost       float64  `json:"cost"`
	Profit     float64  `json:"profit"`
	Return     float64  `json:"return"`
	PerYear    *float64 `json:"per_year,omitempty"`
	CDIShare   float64  `json:"cdi_share"`
	BelowCDI   bool     `json:"below_cdi"`
	Protection float64  `json:"protection"`
	Extrinsic  float64  `json:"extrinsic"`
	Trades     int      `json:"trades"`
	Volume     float64  `json:"volume"`
}

type rateTradesView struct {
	Ticker     string          `json:"ticker"`
	Date       string          `json:"date"`
	Spot       float64         `json:"spot"`
	Selic      float64         `json:"selic"`
	Items      []rateTradeView `json:"items"`
	Total      int             `json:"total"`
	NextCursor string          `json:"next_cursor,omitempty"`
}

func viewRateTrade(c strategy.RateCandidate) rateTradeView {
	o := c.Option
	return rateTradeView{Ticker: o.Ticker, Expiry: formatDate(o.Expiry), Sessions: c.Sessions, Strike: o.Strike, Premium: o.Close,
		Bid: o.Bid, Ask: o.Ask, Cost: c.Cost, Profit: c.Profit, Return: c.Returns.Max, PerYear: c.Returns.PerYear,
		CDIShare: c.Returns.CDIShare, BelowCDI: c.BelowCDI, Protection: c.Protection, Extrinsic: c.Extrinsic,
		Trades: o.Trades, Volume: o.Volume}
}

func (d API) listRateTrades(c *gin.Context) {
	ticker, ok := pathTicker(c)
	if !ok {
		return
	}
	sort, ok := queryOption(c, "sort", string(appstrategy.ByPerYear), string(appstrategy.ByReturn), string(appstrategy.ByProtection),
		string(appstrategy.ByLiquidity), string(appstrategy.ByExpiry))
	if !ok {
		return
	}
	minReturn, ok := queryNumber(c, "min_return", 0, 1)
	if !ok {
		return
	}
	input := appstrategy.RateTradesInput{User: userOf(c), Ticker: ticker, Sort: appstrategy.RateSort(sort), MinReturn: minReturn}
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
	list, err := d.RateTrades.Execute(c.Request.Context(), input)
	if err != nil {
		d.fail(c, err)
		return
	}
	all := list.Candidates
	page := all[min(offset, len(all)):min(offset+limit, len(all))]
	view := rateTradesView{Ticker: list.Ticker, Date: formatDate(list.Date), Spot: list.Spot, Selic: list.Selic,
		Items: mapped(page, viewRateTrade), Total: len(all)}
	if offset+limit < len(all) {
		view.NextCursor = strconv.Itoa(offset + limit)
	}
	c.JSON(http.StatusOK, view)
}
