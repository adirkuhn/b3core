package market

import "github.com/adirkuhn/b3core/domain/chart"

// ResampleBars joins daily bars into weeks or months. Trades, quantity and
// turnover add up, the average is the one of the whole period, and the
// volatility is the last one known.
func ResampleBars(bars []AssetBar, interval chart.Interval) []AssetBar {
	if interval == chart.Daily {
		return bars
	}
	var out []AssetBar
	for _, b := range bars {
		if n := len(out); n > 0 && chart.PeriodStart(out[n-1].Date, interval).Equal(chart.PeriodStart(b.Date, interval)) {
			last := &out[n-1]
			last.High, last.Low, last.Close = max(last.High, b.High), min(last.Low, b.Low), b.Close
			last.Volume, last.Trades, last.Quantity = last.Volume+b.Volume, last.Trades+b.Trades, last.Quantity+b.Quantity
			last.Distribution = b.Distribution
			if last.Quantity > 0 {
				last.Average = last.Volume / float64(last.Quantity)
			}
			if b.Volatility != nil {
				last.Volatility = b.Volatility
			}
			continue
		}
		out = append(out, b)
	}
	return out
}
