package httpapi

import (
	"net/http"
	"slices"

	"github.com/gin-gonic/gin"

	"github.com/adirkuhn/b3core/application/market"
	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/swing"
)

type swingList struct {
	Session    string      `json:"session,omitempty"`
	Watched    []swingItem `json:"watched"`
	MostTraded []swingItem `json:"most_traded"`
}

type swingItem struct {
	Ticker    string        `json:"ticker"`
	Name      string        `json:"name,omitempty"`
	Close     *float64      `json:"close,omitempty"`
	Liquidity *float64      `json:"liquidity,omitempty"`
	Idea      *swingIdea    `json:"idea,omitempty"`
	Missing   *swingMissing `json:"missing,omitempty"`
}

type swingIdea struct {
	Setup      string      `json:"setup"`
	Direction  string      `json:"direction"`
	Date       string      `json:"date"`
	ValidUntil string      `json:"valid_until"`
	Entry      float64     `json:"entry"`
	Stop       float64     `json:"stop"`
	Target     float64     `json:"target"`
	Projected  bool        `json:"projected"`
	Gain       float64     `json:"gain"`
	Loss       float64     `json:"loss"`
	RewardRisk float64     `json:"reward_risk"`
	Odds       swingOdds   `json:"odds"`
	Signs      []swingSign `json:"signs"`
}

type swingOdds struct {
	Rate     *float64 `json:"rate,omitempty"`
	Average  *float64 `json:"average,omitempty"`
	Cases    int      `json:"cases"`
	OwnCases int      `json:"own_cases"`
	OwnWins  int      `json:"own_wins"`
	ToTarget int      `json:"to_target,omitempty"`
}

type swingSign struct {
	Name   string  `json:"name"`
	Agrees bool    `json:"agrees"`
	Value  float64 `json:"value"`
	Limit  float64 `json:"limit"`
}

type swingMissing struct {
	Cause     string   `json:"cause"`
	Setup     string   `json:"setup,omitempty"`
	Direction string   `json:"direction,omitempty"`
	Average   *float64 `json:"average,omitempty"`
	Reason    string   `json:"reason,omitempty"`
	Trigger   *float64 `json:"trigger,omitempty"`
}

func viewSwing(i market.SwingItem) swingItem {
	v := swingItem{Ticker: i.Ticker, Name: i.Name}
	if i.Close > 0 {
		v.Close, v.Liquidity = new(i.Close), new(i.Liquidity)
	}
	if idea := i.Idea; idea != nil {
		v.Idea = &swingIdea{Setup: string(idea.Setup), Direction: string(idea.Direction), Date: formatDate(idea.Date),
			ValidUntil: formatDate(idea.ValidUntil), Entry: idea.Entry, Stop: idea.Stop, Target: idea.Target, Projected: idea.Projected,
			Gain: idea.Gain(), Loss: idea.Loss(), RewardRisk: idea.RewardRisk(),
			Odds: swingOdds(idea.Odds),
			Signs: mapped(idea.Signs, func(s swing.Sign) swingSign {
				return swingSign{string(s.Name), s.Agrees, s.Value, s.Limit}
			})}
	} else if m := i.Missing; m != nil {
		v.Missing = &swingMissing{string(m.Cause), string(m.Setup), string(m.Direction), m.Average, string(m.Reason), m.Trigger}
	}
	return v
}

func (d API) listSwingIdeas(c *gin.Context) {
	f := swing.Filter{Direction: chart.Direction(c.Query("direction")), Setup: swing.Setup(c.Query("setup"))}
	if f.Direction != "" && f.Direction != chart.Bullish && f.Direction != chart.Bearish {
		invalidParameter(c, "direction")
		return
	}
	if f.Setup != "" && !slices.Contains(swing.Setups, f.Setup) {
		invalidParameter(c, "setup")
		return
	}
	list, err := d.SwingIdeas.List(c.Request.Context(), userOf(c), f)
	if err != nil {
		d.fail(c, err)
		return
	}
	view := swingList{Watched: mapped(list.Watched, viewSwing), MostTraded: mapped(list.MostTraded, viewSwing)}
	if !list.Session.IsZero() {
		view.Session = formatDate(list.Session)
	}
	c.JSON(http.StatusOK, view)
}
