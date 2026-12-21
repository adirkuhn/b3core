package postgres

import (
	"encoding/json"
	"fmt"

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
}

type levelsRow struct {
	Entry       float64  `json:"entry"`
	StopLower   *float64 `json:"stop_lower,omitempty"`
	StopUpper   *float64 `json:"stop_upper,omitempty"`
	TargetLower *float64 `json:"target_lower,omitempty"`
	TargetUpper *float64 `json:"target_upper,omitempty"`
}

func legRows(legs strategy.Position) []legRow {
	rows := make([]legRow, len(legs))
	for i, l := range legs {
		rows[i] = legRow{string(l.Side), string(l.Instrument), l.Ticker, l.Strike, l.Price, l.Quantity}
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
	}
	return legs, nil
}
