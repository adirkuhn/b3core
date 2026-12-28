package chart

// PreviewBreakout tells whether the session of now, read as if it closed at
// its price of now, makes an early breakout of the RSI. The history comes
// oldest first and ends before the session; with the bar of the session in
// it, there is nothing to preview. It is a preview: the close confirms it or
// not.
func PreviewBreakout(history []Bar, now Bar) (Setup, bool) {
	if n := len(history); n > 0 && !history[n-1].Date.Before(now.Date) {
		return Setup{}, false
	}
	bars := append(append(make([]Bar, 0, len(history)+1), history...), now)
	for _, s := range RSIBreakouts(bars) {
		if s.Date.Equal(now.Date) {
			return s, true
		}
	}
	return Setup{}, false
}
