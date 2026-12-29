package httpapi

import (
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	appalerts "github.com/adirkuhn/b3core/application/alerts"
	"github.com/adirkuhn/b3core/domain/alerts"
	"github.com/adirkuhn/b3core/domain/chart"
)

type signalView struct {
	URI         string    `json:"uri"`
	Ticker      string    `json:"ticker"`
	Name        string    `json:"name"`
	Setup       setupView `json:"setup"`
	ConfirmedOn string    `json:"confirmed_on,omitempty"`
	Close       float64   `json:"close"`
	Liquidity   float64   `json:"liquidity"`
	Distance    *float64  `json:"distance,omitempty"`
	Watched     bool      `json:"watched"`
}

func viewSignal(s chart.ListedSignal) signalView {
	v := signalView{URI: s.URI(), Ticker: s.Ticker, Name: s.Name, Setup: viewSetup(s.Setup), Close: s.Close,
		Liquidity: math.Round(s.Liquidity), Watched: s.Watched}
	if s.Setup.ConfirmedOn != nil {
		v.ConfirmedOn = formatDate(*s.Setup.ConfirmedOn)
	}
	if s.Setup.Level != nil && *s.Setup.Level > 0 {
		v.Distance = new(math.Round((s.Close / *s.Setup.Level - 1)*1e4) / 1e4)
	}
	return v
}

type signalPage struct {
	Items      []signalView `json:"items"`
	Total      int          `json:"total"`
	NextCursor string       `json:"next_cursor,omitempty"`
}

func (d API) listSignals(c *gin.Context) {
	var f chart.SignalFilter
	switch setup := chart.SetupName(c.Query("setup")); setup {
	case "", chart.BollingerReentry, chart.RSIEarlyBreakout, chart.RSIDivergence, chart.FalseBreakout:
		f.Setup = setup
	default:
		invalidParameter(c, "setup")
		return
	}
	switch direction := chart.Direction(c.Query("direction")); direction {
	case "", chart.Bullish, chart.Bearish:
		f.Direction = direction
	default:
		invalidParameter(c, "direction")
		return
	}
	switch status := chart.SetupStatus(c.Query("status")); status {
	case "", chart.SetupPending, chart.SetupConfirmed:
		f.Status = status
	default:
		invalidParameter(c, "status")
		return
	}
	limit, ok := pageSize(c)
	if !ok {
		return
	}
	if cursor := c.Query("cursor"); cursor != "" {
		n, err := strconv.Atoi(cursor)
		if err != nil || n < 0 || n > 1_000_000 {
			invalidParameter(c, "cursor")
			return
		}
		f.Offset = n
	}
	f.Limit = limit
	found, total, err := d.Signals.List(c.Request.Context(), userOf(c), f)
	if err != nil {
		d.fail(c, err)
		return
	}
	view := signalPage{Items: mapped(found, viewSignal), Total: total}
	if f.Offset+len(found) < total {
		view.NextCursor = strconv.Itoa(f.Offset + len(found))
	}
	c.JSON(http.StatusOK, view)
}

type alertRuleRequest struct {
	Bullish     *bool     `json:"bullish" validate:"required"`
	Bearish     *bool     `json:"bearish" validate:"required"`
	Tickers     *[]string `json:"tickers" validate:"required,max=50,dive,max=12"`
	OnConfirm   *bool     `json:"on_confirm" validate:"required"`
	Telegram    *bool     `json:"telegram" validate:"required"`
	WatchLevels *bool     `json:"watch_levels" validate:"required"`
	WatchSetups *bool     `json:"watch_setups" validate:"required"`
	WatchIdeas  *bool     `json:"watch_ideas" validate:"required"`
	Journal     *bool     `json:"journal"`
}

type alertRuleView struct {
	Bullish     bool      `json:"bullish"`
	Bearish     bool      `json:"bearish"`
	Tickers     []string  `json:"tickers"`
	OnConfirm   bool      `json:"on_confirm"`
	Telegram    bool      `json:"telegram"`
	WatchLevels bool      `json:"watch_levels"`
	WatchSetups bool      `json:"watch_setups"`
	WatchIdeas  bool      `json:"watch_ideas"`
	Journal     bool      `json:"journal"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func viewAlertRule(r alerts.Rule) alertRuleView {
	tickers := r.Tickers
	if tickers == nil {
		tickers = []string{}
	}
	return alertRuleView{r.Bullish, r.Bearish, tickers, r.OnConfirm, r.Telegram, r.WatchLevels, r.WatchSetups, r.WatchIdeas, r.Journal, r.UpdatedAt.UTC()}
}

func (d API) getAlertRule(c *gin.Context) {
	rule, err := d.AlertRules.Get(c.Request.Context(), userOf(c))
	if err != nil {
		d.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, viewAlertRule(rule))
}

func (d API) saveAlertRule(c *gin.Context) {
	var req alertRuleRequest
	if !decode(c, &req) {
		return
	}
	journal := req.Journal == nil || *req.Journal
	rule, err := d.AlertRules.Save(c.Request.Context(), appalerts.SaveRuleInput{User: userOf(c), Origin: originOf(c),
		Rule: alerts.RuleInput{Bullish: *req.Bullish, Bearish: *req.Bearish, Tickers: *req.Tickers, OnConfirm: *req.OnConfirm, Telegram: *req.Telegram,
			WatchLevels: *req.WatchLevels, WatchSetups: *req.WatchSetups, WatchIdeas: *req.WatchIdeas,
			Journal: journal}})
	if err != nil {
		d.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, viewAlertRule(rule))
}

func (d API) removeAlertRule(c *gin.Context) {
	if err := d.AlertRules.Remove(c.Request.Context(), userOf(c), originOf(c)); err != nil {
		d.fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

type notificationView struct {
	ID          string     `json:"id"`
	URI         string     `json:"uri"`
	Kind        string     `json:"kind"`
	Ticker      string     `json:"ticker"`
	Date        string     `json:"date"`
	Setup       string     `json:"setup,omitempty"`
	Direction   string     `json:"direction,omitempty"`
	ConfirmedOn string     `json:"confirmed_on,omitempty"`
	Level       *float64   `json:"level,omitempty"`
	Mark        string     `json:"mark,omitempty"`
	Price       *float64   `json:"price,omitempty"`
	Structure   string     `json:"structure,omitempty"`
	Cost        *float64   `json:"cost,omitempty"`
	Expiry      string     `json:"expiry,omitempty"`
	TradeID     string     `json:"trade_id,omitempty"`
	Leg         string     `json:"leg,omitempty"`
	Quantity    int64      `json:"quantity,omitempty"`
	Source      string     `json:"source,omitempty"`
	QuotedAt    *time.Time `json:"quoted_at,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
	ReadAt      *time.Time `json:"read_at,omitempty"`
}

func viewNotification(n alerts.Notification) notificationView {
	v := notificationView{ID: n.ID.String(), URI: n.URI(), Kind: string(n.Kind), Ticker: n.Ticker, Date: formatDate(n.Date),
		Setup: string(n.Setup), Direction: string(n.Direction), Level: n.Level, Mark: string(n.Mark), Price: n.Price,
		Structure: n.Structure, Cost: n.Cost, Leg: n.Leg, Quantity: n.Quantity, CreatedAt: n.CreatedAt.UTC()}
	if n.TradeID != uuid.Nil {
		v.TradeID = n.TradeID.String()
	}
	if n.QuotedAt != nil {
		v.Source, v.QuotedAt = string(n.Source), new(n.QuotedAt.UTC())
	}
	if n.ConfirmedOn != nil {
		v.ConfirmedOn = formatDate(*n.ConfirmedOn)
	}
	if n.Expiry != nil {
		v.Expiry = formatDate(*n.Expiry)
	}
	if n.ReadAt != nil {
		v.ReadAt = new(n.ReadAt.UTC())
	}
	return v
}

type inboxView struct {
	Items  []notificationView `json:"items"`
	Unread int                `json:"unread"`
}

func (d API) listNotifications(c *gin.Context) {
	limit, ok := pageSize(c)
	if !ok {
		return
	}
	inbox, err := d.Notifications.List(c.Request.Context(), userOf(c), limit)
	if err != nil {
		d.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, inboxView{Items: mapped(inbox.Items, viewNotification), Unread: inbox.Unread})
}

type previewsView struct {
	Items []notificationView `json:"items"`
}

// listRealtimeSignals lists the previews of the session that the Profit of
// the user made.
func (d API) listRealtimeSignals(c *gin.Context) {
	items, err := d.Notifications.Previews(c.Request.Context(), userOf(c))
	if err != nil {
		d.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, previewsView{Items: mapped(items, viewNotification)})
}

func (d API) readNotifications(c *gin.Context) {
	n, err := d.Notifications.MarkRead(c.Request.Context(), userOf(c), originOf(c))
	if err != nil {
		d.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"count": n})
}

func (d API) getTelegram(c *gin.Context) {
	status, err := d.Telegram.Status(c.Request.Context(), userOf(c))
	if err != nil {
		d.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"available": status.Available, "linked": status.Linked})
}

func (d API) linkTelegram(c *gin.Context) {
	link, err := d.Telegram.Link(c.Request.Context(), userOf(c), originOf(c))
	if err != nil {
		d.fail(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"url": link.URL, "expires_at": link.ExpiresAt.UTC()})
}

func (d API) unlinkTelegram(c *gin.Context) {
	if err := d.Telegram.Unlink(c.Request.Context(), userOf(c), originOf(c)); err != nil {
		d.fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
