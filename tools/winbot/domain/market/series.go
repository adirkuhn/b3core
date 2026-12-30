package market

// Series keeps the last closed bars of one frame, the oldest first.
type Series struct {
	frame Timeframe
	max   int
	bars  []Bar
}

// NewSeries keeps up to size bars of a frame.
func NewSeries(frame Timeframe, size int) *Series {
	return &Series{frame: frame, max: size, bars: make([]Bar, 0, size)}
}

// Frame is the frame of the bars.
func (s *Series) Frame() Timeframe { return s.frame }

// Append adds a closed bar. A bar of the same start as the last replaces it,
// and an older one is ignored.
func (s *Series) Append(b Bar) {
	if n := len(s.bars); n > 0 {
		last := s.bars[n-1].Start
		switch {
		case b.Start.Equal(last):
			s.bars[n-1] = b
			return
		case b.Start.Before(last):
			return
		}
	}
	if len(s.bars) == s.max {
		copy(s.bars, s.bars[1:])
		s.bars = s.bars[:len(s.bars)-1]
	}
	s.bars = append(s.bars, b)
}

// Bars returns a copy of the bars, the oldest first.
func (s *Series) Bars() []Bar { return append([]Bar(nil), s.bars...) }

// View is the bars kept, without a copy: read them before the next Append,
// which may move them, and never change them. An append to the view cannot
// reach the series.
func (s *Series) View() []Bar { return s.bars[:len(s.bars):len(s.bars)] }

// Len is the number of bars kept.
func (s *Series) Len() int { return len(s.bars) }
