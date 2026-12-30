package market

import "time"

// Aggregator builds the bars of one frame from ticks. Brasília is a whole
// number of hours from UTC, so bars truncated in UTC start on the local clock.
type Aggregator struct {
	frame   Timeframe
	current Bar
	end     time.Time
	open    bool
	// closed is the start of the last bar closed: a tick of it or before
	// came too late and is ignored.
	closed time.Time
}

// LateTicks is how long after its end the clock waits to close a bar with no
// new tick: the ticks of MetaTrader 5 come a little late.
const LateTicks = 2 * time.Second

// NewAggregator builds bars of a frame.
func NewAggregator(frame Timeframe) *Aggregator { return &Aggregator{frame: frame} }

// Add takes a tick and returns the bar it closed, if any. A tick older than the
// bar being built is ignored.
func (a *Aggregator) Add(t Tick) []Bar {
	// Most ticks fall in the bar being built: no need to find their start.
	if a.open && !t.At.Before(a.current.Start) && t.At.Before(a.end) {
		a.take(t)
		return nil
	}
	start := t.At.Truncate(a.frame.Duration())
	if a.open && start.Before(a.current.Start) || !a.closed.IsZero() && !start.After(a.closed) {
		return nil
	}
	var closed []Bar
	if a.open && start.After(a.current.Start) {
		closed = append(closed, a.current)
		a.open, a.closed = false, a.current.Start
	}
	if !a.open {
		a.current = Bar{Start: start, Frame: a.frame, Open: t.Last, High: t.Last, Low: t.Last, Close: t.Last}
		a.end, a.open = a.current.End(), true
	}
	a.take(t)
	return closed
}

func (a *Aggregator) take(t Tick) {
	a.current.High = max(a.current.High, t.Last)
	a.current.Low = min(a.current.Low, t.Last)
	a.current.Close = t.Last
	a.current.Volume += t.Volume
}

// CloseUntil closes the bar being built when its time and LateTicks are over
// at now, even without a new tick.
func (a *Aggregator) CloseUntil(now time.Time) []Bar {
	if !a.open || now.Before(a.current.End().Add(LateTicks)) {
		return nil
	}
	a.open, a.closed = false, a.current.Start
	return []Bar{a.current}
}

// Current is the bar being built; its Start is zero when there is none.
func (a *Aggregator) Current() Bar {
	if !a.open {
		return Bar{}
	}
	return a.current
}
