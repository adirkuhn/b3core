package chart

import "time"

// Interval is the time one candle covers.
type Interval string

// The intervals.
const (
	Daily   Interval = "day"
	Weekly  Interval = "week"
	Monthly Interval = "month"
)

// Resample joins daily bars into weeks, from Monday, or calendar months. A
// joined bar carries the date of its first session.
func Resample(bars []Bar, interval Interval) []Bar {
	var out []Bar
	for _, b := range bars {
		if n := len(out); n > 0 && PeriodStart(out[n-1].Date, interval).Equal(PeriodStart(b.Date, interval)) {
			last := &out[n-1]
			last.High, last.Low = max(last.High, b.High), min(last.Low, b.Low)
			last.Close, last.Volume, last.Distribution = b.Close, last.Volume+b.Volume, b.Distribution
			continue
		}
		out = append(out, b)
	}
	return out
}

// PeriodStart is the Monday of the week, or the first day of the month, of a date.
func PeriodStart(d time.Time, interval Interval) time.Time {
	switch interval {
	case Monthly:
		return time.Date(d.Year(), d.Month(), 1, 0, 0, 0, 0, time.UTC)
	case Weekly:
		return d.AddDate(0, 0, -(int(d.Weekday())+6)%7)
	default:
		return d
	}
}
