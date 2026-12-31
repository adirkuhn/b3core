package trade

import (
	"slices"
	"time"

	"github.com/adirkuhn/b3core/tools/winbot/domain/risk"
)

// Book is the trades of strategies traded together, a slot each, under one
// daily loss: once the trades of a day closed so far lost maxDailyLoss, no
// slot opens another that day, and a trade risking more than the day has
// left is not opened. The slots hold each strategy's trades as it traded
// alone. A trade open when the day stops runs to its own exit. The book is
// in the order the trades closed.
func Book(slots [][]Trade, maxDailyLoss risk.Money, dayOf func(time.Time) string) []Trade {
	var all []Trade
	for _, s := range slots {
		all = append(all, s...)
	}
	slices.SortStableFunc(all, func(a, b Trade) int { return a.OpenedAt.Compare(b.OpenedAt) })
	var kept []Trade
	for _, t := range all {
		day := dayOf(t.OpenedAt)
		var realized risk.Money
		for _, k := range kept {
			if dayOf(k.OpenedAt) == day && !k.ClosedAt.After(t.OpenedAt) {
				realized += k.Net
			}
		}
		left := maxDailyLoss + realized
		if left <= 0 || t.Plan.Risk > left {
			continue
		}
		kept = append(kept, t)
	}
	slices.SortStableFunc(kept, func(a, b Trade) int { return a.ClosedAt.Compare(b.ClosedAt) })
	return kept
}
