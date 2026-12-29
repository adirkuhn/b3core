package httpapi

import (
	"errors"
	"fmt"
	"math"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	apprealtime "github.com/adirkuhn/b3core/application/realtime"
	"github.com/adirkuhn/b3core/domain/realtime"
)

const (
	// maxQuotesSize holds 2000 quotes with room to spare.
	maxQuotesSize = 1 << 20
	// quotesPushLimit is how many pushes of quotes a key makes in a minute:
	// the focus every 5 seconds, the batches of the weeklies and the rest.
	quotesPushLimit = 30
	// maxQuotesRead is how many tickers a read of quotes asks for.
	maxQuotesRead = 50
	// focusReadLimit is how many reads of the focus a user makes in a minute:
	// the collector every 5 seconds, with room.
	focusReadLimit = 30
	// busyRetry is when a collector tries a push again after a busy answer.
	busyRetry = "15"
)

type realtimeQuoteInput struct {
	Ticker        string     `json:"ticker" validate:"required,max=12"`
	Last          *float64   `json:"last" validate:"omitnil,gt=0,lte=1000000"`
	Bid           *float64   `json:"bid" validate:"omitnil,gt=0,lte=1000000"`
	Ask           *float64   `json:"ask" validate:"omitnil,gt=0,lte=1000000"`
	Open          *float64   `json:"open" validate:"omitnil,gt=0,lte=1000000"`
	High          *float64   `json:"high" validate:"omitnil,gt=0,lte=1000000"`
	Low           *float64   `json:"low" validate:"omitnil,gt=0,lte=1000000"`
	PreviousClose *float64   `json:"previous_close" validate:"omitnil,gt=0,lte=1000000"`
	Trades        *int64     `json:"trades" validate:"omitnil,gte=0"`
	Volume        *float64   `json:"volume" validate:"omitnil,gte=0,lte=1000000000000000"`
	TradedAt      *time.Time `json:"traded_at"`
	QuotedAt      *time.Time `json:"quoted_at" validate:"required"`
	// FreshFor is in seconds: how long the quote prices.
	FreshFor *int `json:"fresh_for" validate:"omitnil,gte=60,lte=1200"`
}

type realtimeQuotesInput struct {
	Source string               `json:"source" validate:"required,oneof=profit"`
	Quotes []realtimeQuoteInput `json:"quotes" validate:"required,min=1,max=2000,dive"`
}

type realtimeQuotesPushView struct {
	Kept    int `json:"kept"`
	Ignored int `json:"ignored"`
}

type realtimeQuoteView struct {
	Ticker        string     `json:"ticker"`
	Last          *float64   `json:"last"`
	Bid           *float64   `json:"bid"`
	Ask           *float64   `json:"ask"`
	Spread        *float64   `json:"spread"`
	Open          *float64   `json:"open"`
	High          *float64   `json:"high"`
	Low           *float64   `json:"low"`
	PreviousClose *float64   `json:"previous_close"`
	Trades        *int64     `json:"trades"`
	Volume        *float64   `json:"volume"`
	TradedAt      *time.Time `json:"traded_at"`
	QuotedAt      time.Time  `json:"quoted_at"`
	FreshUntil    time.Time  `json:"fresh_until"`
}

type realtimeQuotesView struct {
	Source string              `json:"source"`
	Items  []realtimeQuoteView `json:"items"`
}

type realtimeQuoteHistoryView struct {
	Ticker string              `json:"ticker"`
	Source string              `json:"source"`
	Items  []realtimeQuoteView `json:"items"`
}

type realtimeTickersView struct {
	Tickers []string `json:"tickers"`
	Options []string `json:"options"`
	Weekly  []string `json:"weekly"`
}

type realtimeFocusView struct {
	Shares  []string `json:"shares"`
	Options []string `json:"options"`
}

func quoteView(q realtime.Quote) realtimeQuoteView {
	v := realtimeQuoteView{Ticker: q.Ticker, Last: q.Last, Bid: q.Bid, Ask: q.Ask, Open: q.Open, High: q.High, Low: q.Low,
		PreviousClose: q.PreviousClose, Trades: q.Trades, Volume: q.Volume, QuotedAt: q.QuotedAt.UTC(), FreshUntil: q.FreshUntil().UTC()}
	if spread, ok := q.Spread(); ok {
		v.Spread = new(math.Round(spread*1e4) / 1e4)
	}
	if q.TradedAt != nil {
		v.TradedAt = new(q.TradedAt.UTC())
	}
	return v
}

func (d API) pushRealtimeQuotes(c *gin.Context) {
	grant, ok := grantOf(c)
	if !ok || !grant.Realtime {
		abort(c, http.StatusForbidden, "REALTIME_KEY_REQUIRED")
		return
	}
	if _, reset, ok := d.Limiter.Take("realtime quotes of "+grant.KeyID.String(), quotesPushLimit); !ok {
		refuseBusy(c, reset)
		return
	}
	var body realtimeQuotesInput
	if !decodeUpTo(c, &body, maxQuotesSize) {
		return
	}
	quotes := make([]realtime.Quote, len(body.Quotes))
	for i, q := range body.Quotes {
		if !realtime.IsTicker(q.Ticker) {
			abort(c, http.StatusBadRequest, "VALIDATION_FAILED", fieldError{Field: "ticker", Code: "INVALID_TICKER"})
			return
		}
		quotes[i] = realtime.Quote{Ticker: q.Ticker, Last: q.Last, Bid: q.Bid, Ask: q.Ask, Open: q.Open, High: q.High, Low: q.Low,
			PreviousClose: q.PreviousClose, Trades: q.Trades, Volume: q.Volume, QuotedAt: q.QuotedAt.UTC()}
		if q.FreshFor != nil {
			quotes[i].FreshFor = time.Duration(*q.FreshFor) * time.Second
		}
		if q.TradedAt != nil {
			quotes[i].TradedAt = new(q.TradedAt.UTC())
		}
	}
	got, err := d.RealtimePushQuotes.Execute(c.Request.Context(), apprealtime.PushQuotesInput{User: userOf(c), KeyID: grant.KeyID,
		Quotes: quotes, Origin: originOf(c)})
	var bad *realtime.QuoteError
	switch {
	case errors.As(err, &bad):
		// The index and field name the quote, so that a collector can tell it.
		abort(c, http.StatusBadRequest, "INVALID_QUOTES", fieldError{Field: fmt.Sprintf("quotes[%d].%s", bad.Index, bad.Field), Code: bad.Code})
	case errors.Is(err, realtime.ErrInvalid):
		abort(c, http.StatusBadRequest, "INVALID_QUOTES")
	case errors.Is(err, realtime.ErrBusy):
		c.Header("Retry-After", busyRetry)
		abort(c, http.StatusServiceUnavailable, "SERVICE_BUSY")
	case err != nil:
		d.fail(c, err)
	default:
		c.JSON(http.StatusOK, realtimeQuotesPushView{Kept: got.Kept, Ignored: got.Ignored})
	}
}

func (d API) listRealtimeQuotes(c *gin.Context) {
	if share, ok := c.GetQuery("underlying"); ok {
		d.listRealtimeFamily(c, share)
		return
	}
	asked := strings.Split(c.Query("tickers"), ",")
	if len(asked) > maxQuotesRead {
		invalidParameter(c, "tickers")
		return
	}
	var tickers []string
	for _, t := range asked {
		if !realtime.IsTicker(t) {
			invalidParameter(c, "tickers")
			return
		}
		if !slices.Contains(tickers, t) {
			tickers = append(tickers, t)
		}
	}
	quotes, err := d.RealtimeQuotes.Latest(c.Request.Context(), userOf(c), tickers)
	if err != nil {
		d.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, quotesView(quotes))
}

// listRealtimeFamily answers the quotes of a share and of its options.
func (d API) listRealtimeFamily(c *gin.Context, share string) {
	if _, both := c.GetQuery("tickers"); both || !realtime.IsTicker(share) || realtime.IsOption(share) {
		invalidParameter(c, "underlying")
		return
	}
	quotes, err := d.RealtimeQuotes.Underlying(c.Request.Context(), userOf(c), share)
	if errors.Is(err, realtime.ErrInvalid) {
		invalidParameter(c, "underlying")
		return
	}
	if err != nil {
		d.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, quotesView(quotes))
}

func quotesView(quotes []realtime.Quote) realtimeQuotesView {
	view := realtimeQuotesView{Source: realtime.Profit, Items: make([]realtimeQuoteView, len(quotes))}
	for i, q := range quotes {
		view.Items[i] = quoteView(q)
	}
	return view
}

func (d API) getRealtimeQuoteHistory(c *gin.Context) {
	ticker := c.Param("ticker")
	if !realtime.IsTicker(ticker) {
		invalidParameter(c, "ticker")
		return
	}
	quotes, err := d.RealtimeQuotes.History(c.Request.Context(), userOf(c), ticker)
	if err != nil {
		d.fail(c, err)
		return
	}
	view := realtimeQuoteHistoryView{Ticker: ticker, Source: realtime.Profit, Items: make([]realtimeQuoteView, len(quotes))}
	for i, q := range quotes {
		view.Items[i] = quoteView(q)
	}
	c.JSON(http.StatusOK, view)
}

// markRealtimeFocus keeps a share in focus while its page is open. The
// realtime key cannot reach it: only the page of the user marks.
func (d API) markRealtimeFocus(c *gin.Context) {
	err := d.RealtimeFocus.Mark(c.Request.Context(), userOf(c), c.Param("ticker"))
	switch {
	case errors.Is(err, realtime.ErrInvalid):
		invalidParameter(c, "ticker")
	case err != nil:
		d.fail(c, err)
	default:
		c.Status(http.StatusNoContent)
	}
}

// readRealtimeFocus tells the collector the shares in focus and their chain.
func (d API) readRealtimeFocus(c *gin.Context) {
	// Each read goes through the chains of the shares in focus.
	if _, reset, ok := d.Limiter.Take("realtime focus of "+userOf(c).UserID.String(), focusReadLimit); !ok {
		refuseBusy(c, reset)
		return
	}
	got, err := d.RealtimeFocus.Read(c.Request.Context(), userOf(c))
	if err != nil {
		d.fail(c, err)
		return
	}
	view := realtimeFocusView{Shares: got.Shares, Options: got.Options}
	if view.Shares == nil {
		view.Shares = []string{}
	}
	if view.Options == nil {
		view.Options = []string{}
	}
	c.JSON(http.StatusOK, view)
}
