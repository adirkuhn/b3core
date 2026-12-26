package strategy

import (
	"testing"

	"github.com/google/uuid"
)

func TestSuggestionsAreSortedByTheChanceChosen(t *testing.T) {
	odd := func(n byte, chart, theory float64, history *History) Suggestion {
		return Suggestion{ID: uuid.UUID{n}, Idea: Idea{ProbChart: chart, ProbTheoretical: theory}, History: history}
	}
	list := []Suggestion{
		odd(1, 0.9, 0.40, nil),
		odd(2, 0.5, 0.70, &History{Wins: 10, Cases: 20}),
		odd(3, 0.7, 0.70, &History{Wins: 18, Cases: 20}),
		odd(4, 0.2, 0.55, &History{Wins: 19, Cases: 20}),
	}
	cases := map[Odds][]byte{
		ByTheoretical: {3, 2, 4, 1},
		ByHistorical:  {4, 3, 2, 1},
		ByChart:       {1, 3, 2, 4},
	}
	for order, want := range cases {
		got := SortByOdds(list, order)
		for i, s := range got {
			if s.ID[0] != want[i] {
				t.Fatalf("%s: got %v at %d, want %v", order, s.ID[0], i, want)
			}
		}
	}
	if list[0].ID[0] != 1 {
		t.Fatal("the list given was changed")
	}
	if !ByChart.Valid() || Odds("price").Valid() {
		t.Fatal("only the orders known are valid")
	}
}
