package realtime

import (
	"math"

	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/pricing"
)

// leastMoves is how many moves of a minute a realized volatility needs.
const leastMoves = 30

// RealizedVolatility is the yearly volatility of the minutes of a share:
// the squared log moves between minutes of the same session added up, the
// mean of the sessions taken as the variance of a day. The minutes come
// oldest first; the gap between sessions is left out.
func RealizedVolatility(minutes []Quote) (float64, bool) {
	sum := map[string]float64{}
	moves := 0
	var last *Quote
	for i := range minutes {
		q := &minutes[i]
		if q.Last == nil || *q.Last <= 0 {
			continue
		}
		day := calendar.Today(q.QuotedAt).Format("2006-01-02")
		if last != nil && calendar.Today(last.QuotedAt).Format("2006-01-02") == day {
			r := math.Log(*q.Last / *last.Last)
			sum[day] += r * r
			moves++
		}
		last = q
	}
	if moves < leastMoves || len(sum) == 0 {
		return 0, false
	}
	var total float64
	for _, v := range sum {
		total += v
	}
	return math.Sqrt(total / float64(len(sum)) * pricing.SessionsPerYear), true
}

// SpreadStat measures the book of a ticker over the minutes kept: the
// spread as a share of the mid, in the minutes that had both sides.
type SpreadStat struct {
	Ticker    string
	Minutes   int
	BothSides int
	Median    *float64
	P90       *float64
}
