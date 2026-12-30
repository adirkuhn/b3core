package signal

import (
	"strings"

	"github.com/adirkuhn/b3core/tools/winbot/domain/market"
)

// Reader assesses the signs as Assess does, but keeps the reading of each
// frame until what it was read from changes: the last bar of the frame, the
// last minute bar of the session, the levels of the day or the signs of the
// frame. A trigger of seconds reads a frame of minutes again only when it
// may tell something new.
type Reader struct {
	kept map[market.Timeframe]keptReading
}

type readingKey struct {
	bars, session       int
	lastBar, lastMinute market.Bar
	levels              Levels
	checks              string
}

type keptReading struct {
	key     readingKey
	reading FrameReading
}

// NewReader keeps no reading yet.
func NewReader() *Reader { return &Reader{kept: map[market.Timeframe]keptReading{}} }

// Assess is what Assess tells of the input.
func (r *Reader) Assess(in Input, rules Rules) Assessment {
	return assess(in, rules, func(frame market.Timeframe, checks []Check, vwap float64) FrameReading {
		bars := in.Bars[frame]
		key := readingKey{bars: len(bars), session: len(in.Session), levels: in.Levels, checks: joined(checks)}
		if len(bars) > 0 {
			key.lastBar = bars[len(bars)-1]
		}
		if len(in.Session) > 0 {
			key.lastMinute = in.Session[len(in.Session)-1]
		}
		if k, ok := r.kept[frame]; ok && k.key == key {
			return k.reading
		}
		reading := read(frame, bars, in.Session, in.Levels, vwap, checks)
		r.kept[frame] = keptReading{key: key, reading: reading}
		return reading
	})
}

func joined(checks []Check) string {
	var b strings.Builder
	for _, c := range checks {
		b.WriteString(string(c))
		b.WriteByte(' ')
	}
	return b.String()
}
