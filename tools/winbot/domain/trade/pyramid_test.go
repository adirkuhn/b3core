package trade_test

import (
	"testing"

	"github.com/adirkuhn/b3core/tools/winbot/domain/risk"
	"github.com/adirkuhn/b3core/tools/winbot/domain/trade"
)

func TestAnAddIsDueAStepOfTheRiskPastTheLastFill(t *testing.T) {
	p := long() // in at 130000, stop at 129900: a step of 1R is 100 points
	if p.AddDue(q(130095, 130100), 1) {
		t.Error("an add before the price went 1R in favour")
	}
	if !p.AddDue(q(130100, 130105), 1) {
		t.Error("no add at 1R in favour")
	}
	if !p.AddDue(q(130050, 130055), 0.5) {
		t.Error("no add at half a step of the risk")
	}
	p = p.Add(130105, t0)
	if p.AddDue(q(130200, 130205), 1) {
		t.Error("the next add counts from the entry, not the last fill")
	}
	if !p.AddDue(q(130205, 130210), 1) {
		t.Error("no add 1R past the last fill")
	}
	s := short() // in at 130000, stop at 130100
	if !s.AddDue(q(129895, 129900), 1) || s.AddDue(q(129905, 129910), 1) {
		t.Error("a short adds 1R under its entry")
	}
}

func TestTheContractsAddedCloseWithThePosition(t *testing.T) {
	p := long().Add(130105, t0)
	if p.Contracts() != 3 || p.MostContracts() != 3 || p.Adds[0] != (trade.Added{Price: 130105, At: t0}) {
		t.Fatalf("contracts = %d, most %d, adds %+v; want 3", p.Contracts(), p.MostContracts(), p.Adds)
	}
	// 2 contracts 300 points up and 1 contract 195 up, at R$0,20 a point.
	want := risk.Money(2*300*20 + 195*20)
	if got := p.Close(t0, 130300, trade.ExitTrail, 0).Net; got != want {
		t.Errorf("net = %s, want %s", got, want)
	}
	if got := p.OpenResult(q(130300, 130305), 0); got != want {
		t.Errorf("open result = %s, want %s", got, want)
	}
	if got := p.Close(t0, 130300, trade.ExitTrail, 100).Net; got != want-3*2*100 {
		t.Errorf("net with costs = %s, want %s", got, want-600)
	}
}

func TestTheLossAtTheStopCountsTheContractsAddedAndTheOneToAdd(t *testing.T) {
	p := long() // 2 contracts risking 100 points each
	if got, want := p.LossAtStop(0, 0), risk.Money(2*100*20); got != want {
		t.Errorf("loss = %s, want %s", got, want)
	}
	if got, want := p.LossAtStop(130105, 0), risk.Money(2*100*20+205*20); got != want {
		t.Errorf("loss with an add = %s, want %s", got, want)
	}
	p.Trailed = 130000 // the stop trailed to the entry
	p = p.Add(130105, t0)
	if got, want := p.LossAtStop(130210, 0), risk.Money(105*20+210*20); got != want {
		t.Errorf("loss once the stop trailed = %s, want %s", got, want)
	}
	p.Trailed = 130150
	if got := p.LossAtStop(0, 0); got != 0 {
		t.Errorf("a stop in profit loses %s", got)
	}
}
