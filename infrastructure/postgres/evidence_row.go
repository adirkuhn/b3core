package postgres

import (
	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/strategy"
)

// evidenceRow is the JSON of what an outlook rests on, inside its column.
type evidenceRow struct {
	Close      float64        `json:"close"`
	Price      float64        `json:"price"`
	Regime     string         `json:"regime"`
	Score      float64        `json:"score"`
	Support    float64        `json:"support"`
	Resistance float64        `json:"resistance"`
	Conditions []conditionRow `json:"conditions"`
	Checks     []checkRow     `json:"checks"`
	Indicators indicatorsRow  `json:"indicators"`
	Watch      *watchPlanRow  `json:"watch,omitempty"`
}

type conditionRow struct {
	Name  chart.ConditionName `json:"name"`
	Met   bool                `json:"met"`
	Value float64             `json:"value"`
	Limit float64             `json:"limit"`
}

type checkRow struct {
	Name     string `json:"name"`
	Supports bool   `json:"supports"`
}

type indicatorsRow struct {
	SMA20          *float64 `json:"sma20,omitempty"`
	SMA50          *float64 `json:"sma50,omitempty"`
	SMA200         *float64 `json:"sma200,omitempty"`
	RSI            *float64 `json:"rsi,omitempty"`
	ATR            *float64 `json:"atr,omitempty"`
	ADX            *float64 `json:"adx,omitempty"`
	PlusDI         *float64 `json:"plus_di,omitempty"`
	MinusDI        *float64 `json:"minus_di,omitempty"`
	BollingerUpper *float64 `json:"bollinger_upper,omitempty"`
	BollingerLower *float64 `json:"bollinger_lower,omitempty"`
	EMA9           *float64 `json:"ema9,omitempty"`
	EMA21          *float64 `json:"ema21,omitempty"`
	MACD           *float64 `json:"macd,omitempty"`
	MACDSignal     *float64 `json:"macd_signal,omitempty"`
	StochasticK    *float64 `json:"stochastic_k,omitempty"`
	StochasticD    *float64 `json:"stochastic_d,omitempty"`
	OBV            *float64 `json:"obv,omitempty"`
	Volume         *float64 `json:"volume,omitempty"`
	VolumeAverage  *float64 `json:"volume_average,omitempty"`
}

type turnRow struct {
	Horizon chart.Horizon `json:"horizon"`
	Price   float64       `json:"price"`
}

type watchHistoryRow struct {
	Episodes int  `json:"episodes"`
	Target   int  `json:"target"`
	Stop     int  `json:"stop"`
	ToTarget *int `json:"to_target,omitempty"`
	ToStop   *int `json:"to_stop,omitempty"`
}

type watchPlanRow struct {
	Confirm     float64          `json:"confirm"`
	Target      float64          `json:"target"`
	Projected   bool             `json:"projected"`
	Stop        *float64         `json:"stop,omitempty"`
	RewardRisk  *float64         `json:"reward_risk,omitempty"`
	Pace        int              `json:"pace"`
	Turns       []turnRow        `json:"turns,omitempty"`
	History     *watchHistoryRow `json:"history,omitempty"`
	VolumeRatio *float64         `json:"volume_ratio,omitempty"`
	RSI         float64          `json:"rsi"`
}

func evidenceRowOf(e *strategy.Evidence) *evidenceRow {
	if e == nil {
		return nil
	}
	row := &evidenceRow{Close: e.Close, Price: e.Price, Regime: string(e.Regime), Score: e.Score, Support: e.Support, Resistance: e.Resistance,
		Indicators: indicatorsRow(e.Indicators)}
	for _, c := range e.Conditions {
		row.Conditions = append(row.Conditions, conditionRow(c))
	}
	for _, c := range e.Checks {
		row.Checks = append(row.Checks, checkRow(c))
	}
	if w := e.Watch; w != nil {
		row.Watch = &watchPlanRow{Confirm: w.Confirm, Target: w.Target, Projected: w.Projected, Stop: w.Stop, RewardRisk: w.RewardRisk,
			Pace: w.Pace, History: (*watchHistoryRow)(w.History), VolumeRatio: w.VolumeRatio, RSI: w.RSI}
		for _, t := range w.Turns {
			row.Watch.Turns = append(row.Watch.Turns, turnRow(t))
		}
	}
	return row
}

func (r *evidenceRow) toDomain() *strategy.Evidence {
	if r == nil {
		return nil
	}
	e := &strategy.Evidence{Close: r.Close, Price: r.Price, Regime: chart.Regime(r.Regime), Score: r.Score, Support: r.Support, Resistance: r.Resistance,
		Indicators: chart.Indicators(r.Indicators)}
	for _, c := range r.Conditions {
		e.Conditions = append(e.Conditions, chart.Condition(c))
	}
	for _, c := range r.Checks {
		e.Checks = append(e.Checks, chart.Check(c))
	}
	if w := r.Watch; w != nil {
		e.Watch = &chart.Watch{Confirm: w.Confirm, Target: w.Target, Projected: w.Projected, Stop: w.Stop, RewardRisk: w.RewardRisk,
			Pace: w.Pace, History: (*chart.History)(w.History), VolumeRatio: w.VolumeRatio, RSI: w.RSI}
		for _, t := range w.Turns {
			e.Watch.Turns = append(e.Watch.Turns, chart.Turn(t))
		}
	}
	return e
}
