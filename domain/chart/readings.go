package chart

// Side says where the close is against an average.
type Side string

// The sides.
const (
	Above Side = "above"
	Below Side = "below"
)

// RSIReading places the RSI between its thresholds and its middle, 50.
type RSIReading string

// The RSI readings.
const (
	RSIOverbought RSIReading = "overbought"
	RSIBullish    RSIReading = "bullish"
	RSIBearish    RSIReading = "bearish"
	RSIOversold   RSIReading = "oversold"
)

// StochasticReading places %K in its range, or says where it heads.
type StochasticReading string

// The stochastic readings.
const (
	StochasticOverbought StochasticReading = "overbought"
	StochasticOversold   StochasticReading = "oversold"
	StochasticRising     StochasticReading = "rising"
	StochasticFalling    StochasticReading = "falling"
)

// MACDReading compares the MACD with its signal.
type MACDReading string

// The MACD readings.
const (
	MACDCrossedUp   MACDReading = "crossed_up"
	MACDCrossedDown MACDReading = "crossed_down"
	MACDAboveSignal MACDReading = "above_signal"
	MACDBelowSignal MACDReading = "below_signal"
)

// ADXReading tells a strong trend and its direction from a weak one.
type ADXReading string

// The ADX readings.
const (
	ADXStrongUp   ADXReading = "strong_up"
	ADXStrongDown ADXReading = "strong_down"
	ADXWeak       ADXReading = "weak"
)

// BollingerReading places the close against the bands.
type BollingerReading string

// The Bollinger readings.
const (
	AboveUpper BollingerReading = "above_upper"
	UpperHalf  BollingerReading = "upper_half"
	LowerHalf  BollingerReading = "lower_half"
	BelowLower BollingerReading = "below_lower"
)

// RangeReading compares the ATR with the price.
type RangeReading string

// The range readings.
const (
	LowRange    RangeReading = "low"
	NormalRange RangeReading = "normal"
	HighRange   RangeReading = "high"
)

// VolumeReading compares the volume of the session with its average.
type VolumeReading string

// The volume readings.
const (
	HighVolume   VolumeReading = "high"
	NormalVolume VolumeReading = "normal"
	LowVolume    VolumeReading = "low"
)

// OBVReading says whether the volume backs the move of the price.
type OBVReading string

// The OBV readings. A divergence is named after the move of the price that the
// volume does not back.
const (
	OBVConfirmsRise OBVReading = "confirms_rise"
	OBVConfirmsFall OBVReading = "confirms_fall"
	OBVDivergesRise OBVReading = "diverges_rise"
	OBVDivergesFall OBVReading = "diverges_fall"
)

// Readings say what each indicator means for the last session, as codes that a
// page turns into sentences. A reading is empty when its indicator has no value.
type Readings struct {
	EMA9, EMA21, SMA20, SMA50, SMA200 Side
	RSI                               RSIReading
	Stochastic                        StochasticReading
	MACD                              MACDReading
	ADX                               ADXReading
	Bollinger                         BollingerReading
	ATR                               RangeReading
	Volume                            VolumeReading
	OBV                               OBVReading
}

const (
	// crossBars is how recent a crossing of the MACD must be to be named.
	crossBars = 3
	// stochasticHigh and stochasticLow are the usual zones of the stochastic.
	stochasticHigh = 80
	stochasticLow  = 20
	// lowRange and highRange are ATRs as shares of the price.
	lowRange  = 0.015
	highRange = 0.03
	// highVolume and lowVolume are shares of the average volume.
	highVolume = 1.5
	lowVolume  = 0.5
	// obvBars is how far back the OBV and the price are compared.
	obvBars = 20
)

// Read turns the indicators of the last session into readings.
func Read(bars []Bar, i Indicators, t Thresholds) Readings {
	var r Readings
	if len(bars) == 0 {
		return r
	}
	last := bars[len(bars)-1].Close
	r.EMA9, r.EMA21, r.SMA20, r.SMA50, r.SMA200 = side(last, i.EMA9), side(last, i.EMA21), side(last, i.SMA20), side(last, i.SMA50), side(last, i.SMA200)
	if i.RSI != nil {
		r.RSI = ReadRSI(*i.RSI, t)
	}
	if i.StochasticK != nil {
		r.Stochastic = readStochastic(*i.StochasticK, *i.StochasticD)
	}
	r.MACD = readMACD(bars)
	if i.ADX != nil && i.PlusDI != nil {
		r.ADX = readADX(*i.ADX, *i.PlusDI, *i.MinusDI, t)
	}
	if i.BollingerUpper != nil {
		r.Bollinger = readBollinger(last, *i.BollingerUpper, *i.BollingerLower)
	}
	if i.ATR != nil && last > 0 {
		r.ATR = readRange(*i.ATR / last)
	}
	if i.Volume != nil && i.VolumeAverage != nil && *i.VolumeAverage > 0 {
		r.Volume = readVolume(*i.Volume / *i.VolumeAverage)
	}
	if i.OBV != nil && len(bars) > obvBars {
		obv := onBalance(bars)
		r.OBV = readOBV(sign(last-bars[len(bars)-1-obvBars].Close), sign(obv[len(obv)-1]-obv[len(obv)-1-obvBars]))
	}
	return r
}

func side(close float64, average *float64) Side {
	switch {
	case average == nil || close == *average:
		return ""
	case close > *average:
		return Above
	default:
		return Below
	}
}

// ReadRSI places the RSI. A threshold counts as reached.
func ReadRSI(value float64, t Thresholds) RSIReading {
	switch {
	case value >= t.Overbought:
		return RSIOverbought
	case value <= t.Oversold:
		return RSIOversold
	case value >= 50:
		return RSIBullish
	default:
		return RSIBearish
	}
}

func readStochastic(k, d float64) StochasticReading {
	switch {
	case k >= stochasticHigh:
		return StochasticOverbought
	case k <= stochasticLow:
		return StochasticOversold
	case k > d:
		return StochasticRising
	default:
		return StochasticFalling
	}
}

func readMACD(bars []Bar) MACDReading {
	line, signal := macd(bars)
	if len(signal) <= crossBars {
		return ""
	}
	gap := func(back int) float64 { return line[len(line)-1-back] - signal[len(signal)-1-back] }
	// crossed reports whether the gap had the other sign, or none, shortly before.
	crossed := func(now int) bool {
		for back := 1; back <= crossBars; back++ {
			if sign(gap(back)) != now {
				return true
			}
		}
		return false
	}
	switch now := gap(0); {
	case now > 0 && crossed(1):
		return MACDCrossedUp
	case now < 0 && crossed(-1):
		return MACDCrossedDown
	case now > 0:
		return MACDAboveSignal
	default:
		return MACDBelowSignal
	}
}

func readADX(adx, plus, minus float64, t Thresholds) ADXReading {
	switch {
	case adx < t.TrendADX || plus == minus:
		return ADXWeak
	case plus > minus:
		return ADXStrongUp
	default:
		return ADXStrongDown
	}
}

func readBollinger(close, upper, lower float64) BollingerReading {
	switch {
	case close > upper:
		return AboveUpper
	case close < lower:
		return BelowLower
	case close >= (upper+lower)/2:
		return UpperHalf
	default:
		return LowerHalf
	}
}

func readRange(share float64) RangeReading {
	switch {
	case share < lowRange:
		return LowRange
	case share > highRange:
		return HighRange
	default:
		return NormalRange
	}
}

func readVolume(ratio float64) VolumeReading {
	switch {
	case ratio >= highVolume:
		return HighVolume
	case ratio <= lowVolume:
		return LowVolume
	default:
		return NormalVolume
	}
}

func readOBV(price, volume int) OBVReading {
	switch {
	case price > 0 && volume > 0:
		return OBVConfirmsRise
	case price < 0 && volume < 0:
		return OBVConfirmsFall
	case price > 0:
		return OBVDivergesRise
	case price < 0:
		return OBVDivergesFall
	default:
		return ""
	}
}
