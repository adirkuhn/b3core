package signal

import (
	"time"

	"github.com/adirkuhn/b3core/tools/winbot/domain/market"
)

// regimeMinBars is the fewest hourly bars a session needs to count: fewer is
// a short or half recorded day.
const regimeMinBars = 6

// RegimeRange is the mean range of the last n sessions before today, each
// its highest high less its lowest low as a percent of its last close, from
// hourly bars. It is not ok with fewer than n sessions of at least
// regimeMinBars bars.
func RegimeRange(bars []market.Bar, dayOf func(time.Time) string, today string, n int) (float64, bool) {
	if n < 1 {
		return 0, false
	}
	type session struct {
		high, low, close market.Points
		bars             int
	}
	var sessions []session
	key := ""
	for i := len(bars) - 1; i >= 0; i-- {
		b := bars[i]
		day := dayOf(b.Start)
		if day >= today {
			continue
		}
		if day != key {
			key = day
			sessions = append(sessions, session{high: b.High, low: b.Low, close: b.Close})
		}
		s := &sessions[len(sessions)-1]
		s.high, s.low, s.bars = max(s.high, b.High), min(s.low, b.Low), s.bars+1
	}
	sum, used := 0.0, 0
	for _, s := range sessions {
		if used == n {
			break
		}
		if s.bars < regimeMinBars || s.close <= 0 {
			continue
		}
		sum += float64(s.high-s.low) / float64(s.close) * 100
		used++
	}
	if used < n {
		return 0, false
	}
	return sum / float64(used), true
}
