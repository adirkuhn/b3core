package market

import "time"

// Aggregator builds the bars of one frame from ticks. Brasília is a whole
// number of hours from UTC, so bars truncated in UTC start on the local clock.
type Aggregator struct {
	frame   Timeframe
	current Bar
	open    bool
}

// NewAggregator builds bars of a frame.
func NewAggregator(frame Timeframe) *Aggregator { return &Aggregator{frame: frame} }

// Add takes a tick and returns the bar it closed, if any. A tick older than the
// bar being built is ignored.
func (a *Aggregator) Add(t Tick) []Bar {
	start := t.At.Truncate(a.frame.Duration())
	if a.open && start.Before(a.current.Start) {
		return nil
	}
	var closed []Bar
	if a.open && start.After(a.current.Start) {
		closed = append(closed, a.current)
		a.open = false
	}
	if !a.open {
		a.current = Bar{Start: start, Frame: a.frame, Open: t.Last, High: t.Last, Low: t.Last, Close: t.Last}
		a.open = true
	}
	a.current.High = max(a.current.High, t.Last)
	a.current.Low = min(a.current.Low, t.Last)
	a.current.Close = t.Last
	a.current.Volume += t.Volume
	return closed
}

// CloseUntil closes the bar being built when its time is over at now, even
// without a new tick.
func (a *Aggregator) CloseUntil(now time.Time) []Bar {
	if !a.open || now.Before(a.current.End()) {
		return nil
	}
	a.open = false
	return []Bar{a.current}
}

// Current is the bar being built; its Start is zero when there is none.
func (a *Aggregator) Current() Bar {
	if !a.open {
		return Bar{}
	}
	return a.current
}
