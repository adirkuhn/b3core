package httpapi

import (
	"errors"
	"math"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	apprealtime "github.com/adirkuhn/b3core/application/realtime"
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
