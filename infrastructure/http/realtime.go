package httpapi

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	apprealtime "github.com/adirkuhn/b3core/application/realtime"
	"github.com/adirkuhn/b3core/domain/realtime"
)

const (
	// maxPushSize holds 500 bars with room to spare.
	maxPushSize = 256 << 10
	// chainLimit is how many lists with the chain a user reads in a minute.
	chainLimit = 2
)

type realtimeBarInput struct {
	Ticker string     `json:"ticker" validate:"required,max=12"`
	At     *time.Time `json:"at" validate:"required"`
	Open   *float64   `json:"open" validate:"required,gt=0,lte=1000000"`
	High   *float64   `json:"high" validate:"required,gt=0,lte=1000000"`
	Low    *float64   `json:"low" validate:"required,gt=0,lte=1000000"`
	Close  *float64   `json:"close" validate:"required,gt=0,lte=1000000"`
	Volume *int64     `json:"volume" validate:"required,gte=0,lte=1000000000000"`
}

type realtimeBarsInput struct {
	Bars []realtimeBarInput `json:"bars" validate:"required,min=1,max=500,dive"`
}

type realtimePushView struct {
	Stored        int `json:"stored"`
	Ignored       int `json:"ignored"`
	Notifications int `json:"notifications"`
}

type realtimeBarView struct {
	At     time.Time `json:"at"`
	Open   float64   `json:"open"`
	High   float64   `json:"high"`
	Low    float64   `json:"low"`
	Close  float64   `json:"close"`
	Volume int64     `json:"volume"`
}

type realtimeBarsView struct {
	Ticker string            `json:"ticker"`
	Source string            `json:"source"`
	Items  []realtimeBarView `json:"items"`
}

func (d API) pushRealtimeBars(c *gin.Context) {
	grant, ok := grantOf(c)
	if !ok || !grant.Realtime {
		abort(c, http.StatusForbidden, "REALTIME_KEY_REQUIRED")
		return
	}
	if _, reset, ok := d.Limiter.Take("realtime push of "+grant.KeyID.String(), 1); !ok {
		refuseBusy(c, reset)
		return
	}
	var body realtimeBarsInput
	if !decodeUpTo(c, &body, maxPushSize) {
		return
	}
	if !validTicker(body.Bars) {
		abort(c, http.StatusBadRequest, "VALIDATION_FAILED", fieldError{Field: "ticker", Code: "INVALID_TICKER"})
		return
	}
	bars := make([]realtime.Bar, len(body.Bars))
	for i, b := range body.Bars {
		bars[i] = realtime.Bar{Ticker: b.Ticker, At: b.At.UTC(), Open: *b.Open, High: *b.High, Low: *b.Low, Close: *b.Close, Volume: *b.Volume}
	}
	got, err := d.RealtimePush.Execute(c.Request.Context(), apprealtime.PushInput{User: userOf(c), KeyID: grant.KeyID, Bars: bars,
		Origin: originOf(c)})
	if err != nil {
		d.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, realtimePushView{Stored: got.Stored, Ignored: got.Ignored, Notifications: got.Notifications})
}

func validTicker(bars []realtimeBarInput) bool {
	for _, b := range bars {
		if !tickerPattern.MatchString(b.Ticker) {
			return false
		}
	}
	return true
}

func (d API) listRealtimeTickers(c *gin.Context) {
	chain := false
	switch c.Query("chain") {
	case "", "false":
	case "true":
		chain = true
		// The chain reads the options of every share: a few calls a minute.
		if _, reset, ok := d.Limiter.Take("realtime chain of "+userOf(c).UserID.String(), chainLimit); !ok {
			refuseBusy(c, reset)
			return
		}
	default:
		invalidParameter(c, "chain")
		return
	}
	got, err := d.RealtimeTickers.Execute(c.Request.Context(), userOf(c), chain)
	if err != nil {
		d.fail(c, err)
		return
	}
	view := realtimeTickersView{Tickers: got.Shares, Options: got.Options, Weekly: got.Weekly}
	if view.Tickers == nil {
		view.Tickers = []string{}
	}
	if view.Options == nil {
		view.Options = []string{}
	}
	if view.Weekly == nil {
		view.Weekly = []string{}
	}
	c.JSON(http.StatusOK, view)
}

func (d API) getRealtimeBars(c *gin.Context) {
	ticker, ok := pathTicker(c)
	if !ok {
		return
	}
	bars, err := d.RealtimeBars.Execute(c.Request.Context(), userOf(c), ticker)
	if err != nil {
		d.fail(c, err)
		return
	}
	view := realtimeBarsView{Ticker: ticker, Source: "mt5", Items: make([]realtimeBarView, len(bars))}
	for i, b := range bars {
		view.Items[i] = realtimeBarView{At: b.At.UTC(), Open: b.Open, High: b.High, Low: b.Low, Close: b.Close, Volume: b.Volume}
	}
	c.JSON(http.StatusOK, view)
}
