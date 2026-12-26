package postgres

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/strategy"
)

type legRow struct {
	Side       string  `json:"side"`
	Instrument string  `json:"instrument"`
	Ticker     string  `json:"ticker"`
	Strike     float64 `json:"strike,omitempty"`
	Price      float64 `json:"price"`
	// Quantity is absent in legs stored before it existed, which were one unit.
	Quantity int `json:"quantity,omitempty"`
	// Later is set on a leg that expires after the others.
	Later *laterRow `json:"later,omitempty"`
}

type laterRow struct {
	Expiry     time.Time `json:"expiry"`
	Years      float64   `json:"years"`
	Volatility float64   `json:"volatility"`
	Rate       float64   `json:"rate"`
}

type levelsRow struct {
	Entry       float64  `json:"entry"`
	StopLower   *float64 `json:"stop_lower,omitempty"`
	StopUpper   *float64 `json:"stop_upper,omitempty"`
	TargetLower *float64 `json:"target_lower,omitempty"`
	TargetUpper *float64 `json:"target_upper,omitempty"`
}

type planRow struct {
	ExitBy         string   `json:"exit_by"`
	MaxCost        *float64 `json:"max_cost,omitempty"`
	TakeProfit     *float64 `json:"take_profit,omitempty"`
	PartialAt      *float64 `json:"partial_at,omitempty"`
	Trigger        string   `json:"trigger,omitempty"`
	Protection     *float64 `json:"protection,omitempty"`
	Danger         *float64 `json:"danger,omitempty"`
	ProfitAtTarget *float64 `json:"profit_at_target,omitempty"`
	Roll           bool     `json:"roll,omitempty"`
	BuyBack        *float64 `json:"buy_back,omitempty"`
	AnnualRate     *float64 `json:"annual_rate,omitempty"`
	Margin         *float64 `json:"margin,omitempty"`
	TypicalMove    *float64 `json:"typical_move,omitempty"`
	PricedMove     *float64 `json:"priced_move,omitempty"`
}

func planRowOf(p strategy.Plan) planRow {
	return planRow{ExitBy: p.ExitBy.Format(time.DateOnly), MaxCost: p.MaxCost, TakeProfit: p.TakeProfit, PartialAt: p.PartialAt,
		Trigger: string(p.Trigger), Protection: p.Protection, Danger: p.Danger, ProfitAtTarget: p.ProfitAtTarget, Roll: p.Roll, BuyBack: p.BuyBack,
		AnnualRate: p.AnnualRate, Margin: p.Margin, TypicalMove: p.TypicalMove, PricedMove: p.PricedMove}
}

func (r planRow) toDomain() (strategy.Plan, error) {
	exitBy, err := time.Parse(time.DateOnly, r.ExitBy)
	if err != nil {
		return strategy.Plan{}, fmt.Errorf("decode plan: %w", err)
	}
	return strategy.Plan{ExitBy: exitBy, MaxCost: r.MaxCost, TakeProfit: r.TakeProfit, PartialAt: r.PartialAt,
		Trigger: chart.SetupName(r.Trigger), Protection: r.Protection, Danger: r.Danger, ProfitAtTarget: r.ProfitAtTarget, Roll: r.Roll, BuyBack: r.BuyBack,
		AnnualRate: r.AnnualRate, Margin: r.Margin, TypicalMove: r.TypicalMove, PricedMove: r.PricedMove}, nil
}

type returnsRow struct {
	Capital   float64  `json:"capital"`
	Max       float64  `json:"max"`
	PerYear   *float64 `json:"per_year,omitempty"`
	CDIPeriod float64  `json:"cdi_period"`
	CDIShare  float64  `json:"cdi_share"`
	Fees      float64  `json:"fees,omitempty"`
	MinProfit *float64 `json:"min_profit,omitempty"`
}

func legRows(legs strategy.Position) []legRow {
	rows := make([]legRow, len(legs))
	for i, l := range legs {
		rows[i] = legRow{Side: string(l.Side), Instrument: string(l.Instrument), Ticker: l.Ticker, Strike: l.Strike, Price: l.Price, Quantity: l.Quantity}
		if later := l.Later; later != nil {
			rows[i].Later = &laterRow{Expiry: later.Expiry, Years: later.Years, Volatility: later.Volatility, Rate: later.Rate}
		}
	}
	return rows
}

func parseLegs(data []byte) (strategy.Position, error) {
	var rows []legRow
	if err := json.Unmarshal(data, &rows); err != nil {
		return nil, fmt.Errorf("decode legs: %w", err)
	}
	legs := make(strategy.Position, len(rows))
	for i, r := range rows {
		legs[i] = strategy.Leg{Side: strategy.Side(r.Side), Instrument: strategy.Instrument(r.Instrument), Ticker: r.Ticker, Strike: r.Strike, Price: r.Price, Quantity: max(r.Quantity, 1)}
		if later := r.Later; later != nil {
			legs[i].Later = &strategy.Later{Expiry: later.Expiry, Years: later.Years, Volatility: later.Volatility, Rate: later.Rate}
		}
	}
	return legs, nil
}
