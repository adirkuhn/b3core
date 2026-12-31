package chart

import (
	"math"
	"slices"
	"time"
)

// SetupName names a known sequence of candles that calls for an entry.
type SetupName string

// The setups.
const (
	// BollingerReentry is a close outside a Bollinger band followed by a strong
	// candle that closes back inside it ("fechou fora, fechou dentro").
	BollingerReentry SetupName = "bollinger_reentry"
	// RSIEarlyBreakout is the RSI (IFR) breaking the line of its last two
	// falling highs, or rising lows, while the price is still short of its
	// highs, or lows, of the same stretch ("rompimento antecipado").
	RSIEarlyBreakout SetupName = "rsi_early_breakout"
	// RSIDivergence is a higher high of the price with a lower high of the RSI,
	// or a lower low with a higher low.
	RSIDivergence SetupName = "rsi_divergence"
)

// SetupStatus tells whether the price went on to break the level of a setup.
type SetupStatus string

// The statuses.
const (
	SetupPending   SetupStatus = "pending"
	SetupConfirmed SetupStatus = "confirmed"
)

// Setup is a setup that completed in a session.
type Setup struct {
	Name      SetupName
	Direction Direction
	Date      time.Time
	// Level is the price whose close beyond confirms the RSI setups, and
	// Status whether a close within setupConfirmBars sessions did.
	Level  *float64
	Status SetupStatus
	// ConfirmedOn is the session whose close confirmed the setup.
	ConfirmedOn *time.Time
	// Line joins two values of the RSI: the line it broke, or its two swings
	// of a divergence. Its points carry the RSI in Price.
	Line *Line
}

// Breakout tells a setup that follows the move through a level from one that
// turns at it.
func (s Setup) Breakout() bool { return s.Name == RSIEarlyBreakout }

// MaxSetups is how many of the latest setups Setups returns.
const MaxSetups = 10

const (
	// strongBody is the smallest share of the range that the body of the
	// re-entry candle takes. A smaller body is indecision.
	strongBody = 0.5
	// hugeRange is how many usual ranges a re-entry candle may cover. A bigger
	// one has already run most of the move.
	hugeRange = 2
)

// Setups returns the latest setups, oldest first.
func Setups(bars []Bar) []Setup {
	all := EverySetup(bars)
	return all[max(0, len(all)-MaxSetups):]
}

// EverySetup returns all setups over the bars, oldest first. What a later
// session does changes only the status of a setup.
func EverySetup(bars []Bar) []Setup {
	var out []Setup
	for i := bollingerPeriod + period; i < len(bars); i++ {
		if d, ok := reentry(bars, i); ok {
			out = append(out, Setup{Name: BollingerReentry, Direction: d, Date: bars[i].Date})
		}
	}
	values := rsiSeries(bars)
	out = append(out, earlyBreakouts(bars, values)...)
	out = append(out, divergences(bars, values)...)
	out = append(out, FalseBreakouts(bars)...)
	slices.SortStableFunc(out, func(a, b Setup) int { return a.Date.Compare(b.Date) })
	return out
}

// reentry tells whether session i closed back inside the band that session
// i-1 closed outside of.
func reentry(bars []Bar, i int) (Direction, bool) {
	before, now := bars[i-1], bars[i]
	lowerBefore, upperBefore := bands(bars[:i])
	lower, upper := bands(bars[:i+1])
	span := now.High - now.Low
	if span <= 0 || math.Abs(now.Close-now.Open) < strongBody*span || span > hugeRange*usualRange(bars[:i]) {
		return "", false
	}
	switch {
	case before.Close < lowerBefore && now.Close > lower && now.Close > now.Open:
		return Bullish, true
	case before.Close > upperBefore && now.Close < upper && now.Close < now.Open:
		return Bearish, true
	}
	return "", false
}

// bands are the Bollinger bands of the last session of the bars.
func bands(bars []Bar) (lower, upper float64) {
	closes := make([]float64, bollingerPeriod)
	for j, b := range bars[len(bars)-bollingerPeriod:] {
		closes[j] = b.Close
	}
	average := mean(closes)
	var squares float64
	for _, c := range closes {
		squares += (c - average) * (c - average)
	}
	width := bollingerWidth * math.Sqrt(squares/bollingerPeriod)
	return average - width, average + width
}

// usualRange is the average true range of the last sessions of the bars.
func usualRange(bars []Bar) float64 {
	var sum float64
	for j := len(bars) - period; j < len(bars); j++ {
		sum += trueRange(bars[j-1], bars[j])
	}
	return sum / period
}
