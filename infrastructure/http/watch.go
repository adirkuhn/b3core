package httpapi

import (
	"math"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	appwatch "github.com/adirkuhn/b3core/application/watch"
	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/strategy"
	"github.com/adirkuhn/b3core/domain/watch"
)

type watchIdeaView struct {
	Structure       string  `json:"structure"`
	Date            string  `json:"date"`
	Expiry          string  `json:"expiry"`
	Cost            float64 `json:"cost"`
	ProbChart       float64 `json:"prob_chart"`
	ProbTheoretical float64 `json:"prob_theoretical"`
}

func viewWatchIdea(s strategy.Scenario) watchIdeaView {
	v := watchIdeaView{Structure: string(s.Structure), Date: formatDate(s.Date), Expiry: formatDate(s.Expiry),
		Cost: math.Round(s.Legs.Cost()*100) / 100}
	if s.Idea != nil {
		v.ProbChart, v.ProbTheoretical = s.Idea.ProbChart, s.Idea.ProbTheoretical
	}
	return v
}

type watchEntryView struct {
	Structure string         `json:"structure"`
	Target    float64        `json:"target"`
	UpdatedAt time.Time      `json:"updated_at"`
	Idea      *watchIdeaView `json:"idea,omitempty"`
}

func viewWatchEntry(e watch.Entry) watchEntryView {
	return watchEntryView{Structure: string(e.Structure), Target: e.Target, UpdatedAt: e.UpdatedAt.UTC()}
}

type watchBarView struct {
	Date   string   `json:"date"`
	Open   float64  `json:"open"`
	High   float64  `json:"high"`
	Low    float64  `json:"low"`
	Close  float64  `json:"close"`
	Change *float64 `json:"change,omitempty"`
}

func viewWatchBar(last, before *market.AssetBar) *watchBarView {
	if last == nil {
		return nil
	}
	v := &watchBarView{Date: formatDate(last.Date), Open: last.Open, High: last.High, Low: last.Low, Close: last.Close}
	if before != nil && before.Close > 0 {
		v.Change = new(math.Round((last.Close/before.Close-1)*1e4) / 1e4)
	}
	return v
}

type watchItemView struct {
	Ticker    string           `json:"ticker"`
	BuyBelow  *float64         `json:"buy_below,omitempty"`
	SellAbove *float64         `json:"sell_above,omitempty"`
	UpdatedAt time.Time        `json:"updated_at"`
	Last      *watchBarView    `json:"last,omitempty"`
	Entries   []watchEntryView `json:"entries"`
	Signals   []setupView      `json:"signals"`
	Ideas     []watchIdeaView  `json:"ideas"`
}

func viewWatchItem(item watch.Item) watchItemView {
	return watchItemView{Ticker: item.Ticker, BuyBelow: item.BuyBelow, SellAbove: item.SellAbove, UpdatedAt: item.UpdatedAt.UTC(),
		Entries: mapped(item.Entries, viewWatchEntry), Signals: []setupView{}, Ideas: []watchIdeaView{}}
}

func viewSummary(s appwatch.Summary) watchItemView {
	v := viewWatchItem(s.Item)
	v.Last = viewWatchBar(s.Last, s.Before)
	v.Signals = mapped(s.Signals, func(l chart.ListedSignal) setupView { return viewSetup(l.Setup) })
	v.Ideas = mapped(s.Ideas, viewWatchIdea)
	for i, e := range v.Entries {
		for _, idea := range v.Ideas {
			if idea.Structure == e.Structure {
				v.Entries[i].Idea = new(idea)
			}
		}
	}
	return v
}

func (d API) listWatchlist(c *gin.Context) {
	found, err := d.Watchlist.List(c.Request.Context(), userOf(c))
	if err != nil {
		d.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": mapped(found, viewSummary)})
}

type watchItemRequest struct {
	BuyBelow  *float64 `json:"buy_below" validate:"omitempty,gt=0,lte=1000000"`
	SellAbove *float64 `json:"sell_above" validate:"omitempty,gt=0,lte=1000000"`
}

func (d API) saveWatchItem(c *gin.Context) {
	ticker, ok := pathTicker(c)
	if !ok {
		return
	}
	var req watchItemRequest
	if !decode(c, &req) {
		return
	}
	item, err := d.Watchlist.Save(c.Request.Context(), appwatch.SaveItemInput{User: userOf(c), Ticker: ticker, BuyBelow: req.BuyBelow,
		SellAbove: req.SellAbove, Origin: originOf(c)})
	if err != nil {
		d.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, viewWatchItem(item))
}

func (d API) removeWatchItem(c *gin.Context) {
	ticker, ok := pathTicker(c)
	if !ok {
		return
	}
	if err := d.Watchlist.Remove(c.Request.Context(), userOf(c), ticker, originOf(c)); err != nil {
		d.fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func pathStructure(c *gin.Context) (strategy.Structure, bool) {
	structure := strategy.Structure(c.Param("structure"))
	if !structurePattern.MatchString(string(structure)) || structure == strategy.Custom {
		invalidParameter(c, "structure")
		return "", false
	}
	return structure, true
}

type watchEntryRequest struct {
	Target *float64 `json:"target" validate:"required,gte=-1000000,lte=1000000"`
}

func (d API) saveWatchEntry(c *gin.Context) {
	ticker, ok := pathTicker(c)
	if !ok {
		return
	}
	structure, ok := pathStructure(c)
	if !ok {
		return
	}
	var req watchEntryRequest
	if !decode(c, &req) {
		return
	}
	entry, err := d.Watchlist.SaveEntry(c.Request.Context(), appwatch.SaveEntryInput{User: userOf(c), Ticker: ticker, Structure: structure,
		Target: *req.Target, Origin: originOf(c)})
	if err != nil {
		d.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, viewWatchEntry(entry))
}

func (d API) removeWatchEntry(c *gin.Context) {
	ticker, ok := pathTicker(c)
	if !ok {
		return
	}
	structure, ok := pathStructure(c)
	if !ok {
		return
	}
	if err := d.Watchlist.RemoveEntry(c.Request.Context(), userOf(c), ticker, structure, originOf(c)); err != nil {
		d.fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
