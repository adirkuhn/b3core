package strategy

import (
	"cmp"
	"slices"
)

// Odds is the chance by which ideas are listed, the highest first. The
// chances stay apart: one decides the order and the next ones break ties.
type Odds string

const (
	ByTheoretical Odds = "theoretical"
	ByHistorical  Odds = "historical"
	ByChart       Odds = "chart"
)

// Valid tells an order that is known.
func (o Odds) Valid() bool {
	return o == ByTheoretical || o == ByHistorical || o == ByChart
}

// historical is the rate of the past cases, below any rate when there are none.
func historical(s Suggestion) float64 {
	if s.History == nil {
		return -1
	}
	return s.History.Rate()
}

// SortByOdds returns a sorted copy, the highest chance first, then the
// newest; an unknown order sorts by the theoretical chance.
func SortByOdds(list []Suggestion, o Odds) []Suggestion {
	keys := map[Odds][]func(Suggestion) float64{
		ByTheoretical: {func(s Suggestion) float64 { return s.ProbTheoretical }, historical, func(s Suggestion) float64 { return s.ProbChart }},
		ByHistorical:  {historical, func(s Suggestion) float64 { return s.ProbTheoretical }, func(s Suggestion) float64 { return s.ProbChart }},
		ByChart:       {func(s Suggestion) float64 { return s.ProbChart }, func(s Suggestion) float64 { return s.ProbTheoretical }, historical},
	}
	by, ok := keys[o]
	if !ok {
		by = keys[ByTheoretical]
	}
	out := slices.Clone(list)
	slices.SortStableFunc(out, func(a, b Suggestion) int {
		for _, key := range by {
			if c := cmp.Compare(key(b), key(a)); c != 0 {
				return c
			}
		}
		return cmp.Compare(b.ID.String(), a.ID.String())
	})
	return out
}
