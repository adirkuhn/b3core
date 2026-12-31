package trade

import (
	"slices"
	"time"

	"github.com/adirkuhn/b3core/tools/winbot/domain/risk"
)

// Book is the trades of strategies traded together, a slot each, under one
// daily loss and one limit of contracts. The slots hold each strategy's
// trades as it traded alone, and the book plays them in the order they
// happened:
//
//   - once the trades of a day closed so far lost maxDailyLoss, no slot opens
//     another that day, and a trade risking more than the day has left is
//     not opened;
//   - with maxContracts above 0, a trade that would hold more contracts open
//     across the slots is not opened, and an add that would is not sent, nor
//     the adds of that trade after it. Its net is then without them, at
//     costPerSide a contract a side.
//
// A trade open when the day stops runs to its own exit. The book is in the
// order the trades closed.
func Book(slots [][]Trade, maxDailyLoss risk.Money, maxContracts int, costPerSide risk.Money, dayOf func(time.Time) string) []Trade {
	type event struct {
		at    time.Time
		kind  int // 0 close, 1 open, 2 add, 3 close: a close frees its contracts first
		trade int
	}
	var all []Trade
	for _, s := range slots {
		all = append(all, s...)
	}
	var events []event
	for i, t := range all {
		// A trade closed the moment it opened closes after its open.
		closing := 0
		if !t.ClosedAt.After(t.OpenedAt) {
			closing = 3
		}
		events = append(events, event{t.OpenedAt, 1, i}, event{t.ClosedAt, closing, i})
		for _, a := range t.Adds {
			events = append(events, event{a.At, 2, i})
		}
	}
	slices.SortStableFunc(events, func(a, b event) int {
		if c := a.at.Compare(b.at); c != 0 {
			return c
		}
		return a.kind - b.kind
	})
	in := make([]bool, len(all))
	adds := make([]int, len(all))    // the adds kept
	capped := make([]bool, len(all)) // an add was refused: no more of that trade
	realized := map[string]risk.Money{}
	held := 0
	var kept []Trade
	for _, e := range events {
		t := all[e.trade]
		switch e.kind {
		case 1:
			left := maxDailyLoss + realized[dayOf(t.OpenedAt)]
			if left <= 0 || t.Plan.Risk > left || maxContracts > 0 && held+t.Plan.Contracts > maxContracts {
				continue
			}
			in[e.trade], held = true, held+t.Plan.Contracts
		case 2:
			if !in[e.trade] || capped[e.trade] {
				continue
			}
			if maxContracts > 0 && held+1 > maxContracts {
				capped[e.trade] = true
				continue
			}
			adds[e.trade]++
			held++
		case 0, 3:
			if !in[e.trade] {
				continue
			}
			held -= t.Plan.Contracts + adds[e.trade]
			for _, a := range t.Adds[adds[e.trade]:] {
				t.Net -= risk.Result(t.Plan.Side, a.Price, t.Exit, 1, costPerSide)
			}
			t.Adds = slices.Clone(t.Adds[:adds[e.trade]])
			realized[dayOf(t.OpenedAt)] += t.Net
			kept = append(kept, t)
		}
	}
	return kept
}
