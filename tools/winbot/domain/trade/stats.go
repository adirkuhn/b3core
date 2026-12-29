package trade

import "github.com/adirkuhn/b3core/tools/winbot/domain/risk"

// Stats sums up closed trades. Rates and factors are not money, so they are
// float64.
type Stats struct {
	Trades, Wins, Losses   int
	WinRate, LossRate      float64 // percent
	Net                    risk.Money
	GrossProfit, GrossLoss risk.Money
	AverageWin             risk.Money
	AverageLoss            risk.Money // positive
	// ProfitFactor is the gross profit per gross loss, and Payoff the average
	// win per average loss. Both are 0 when there is no loss.
	ProfitFactor, Payoff float64
	// MaxDrawdown is the largest fall of the running result from its peak.
	MaxDrawdown risk.Money
	Best, Worst risk.Money
}

// Summarize the trades, the oldest first.
func Summarize(trades []Trade) Stats {
	var s Stats
	var running, peak risk.Money
	for i, t := range trades {
		s.Trades++
		if i == 0 || t.Net > s.Best {
			s.Best = t.Net
		}
		if i == 0 || t.Net < s.Worst {
			s.Worst = t.Net
		}
		if t.Win() {
			s.Wins++
			s.GrossProfit += t.Net
		} else {
			s.Losses++
			s.GrossLoss -= t.Net
		}
		running += t.Net
		peak = max(peak, running)
		s.MaxDrawdown = max(s.MaxDrawdown, peak-running)
	}
	s.Net = s.GrossProfit - s.GrossLoss
	if s.Trades == 0 {
		return s
	}
	s.WinRate = float64(s.Wins) * 100 / float64(s.Trades)
	s.LossRate = float64(s.Losses) * 100 / float64(s.Trades)
	if s.Wins > 0 {
		s.AverageWin = s.GrossProfit / risk.Money(s.Wins)
	}
	if s.Losses > 0 {
		s.AverageLoss = s.GrossLoss / risk.Money(s.Losses)
	}
	if s.GrossLoss > 0 {
		s.ProfitFactor = float64(s.GrossProfit) / float64(s.GrossLoss)
	}
	if s.AverageLoss > 0 {
		s.Payoff = float64(s.AverageWin) / float64(s.AverageLoss)
	}
	return s
}
