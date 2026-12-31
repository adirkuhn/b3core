package simbroker_test

import (
	"context"
	"testing"
	"time"

	"github.com/adirkuhn/b3core/tools/winbot/domain/market"
	"github.com/adirkuhn/b3core/tools/winbot/domain/risk"
	"github.com/adirkuhn/b3core/tools/winbot/domain/signal"
	"github.com/adirkuhn/b3core/tools/winbot/domain/trade"
	"github.com/adirkuhn/b3core/tools/winbot/infrastructure/simbroker"
)

var at = time.Date(2026, 12, 29, 14, 0, 0, 0, time.UTC)

func TestFills(t *testing.T) {
	b := simbroker.New(5)
	ctx := context.Background()
	tick := market.Tick{At: at, Last: 130000, Bid: 129995, Ask: 130000}

	long, err := b.Open(ctx, "WING27", risk.Plan{Side: signal.Long, Entry: 130000}, tick)
	if err != nil || long.Price != 130005 || long.ID == "" || !long.At.Equal(at) {
		t.Errorf("long fill = %+v, %v; want the ask plus slippage", long, err)
	}
	short, _ := b.Open(ctx, "WING27", risk.Plan{Side: signal.Short, Entry: 129995}, tick)
	if short.Price != 129990 || short.ID == long.ID {
		t.Errorf("short fill = %+v; want the bid less slippage and a new id", short)
	}
	pos := trade.Position{Plan: risk.Plan{Side: signal.Long, Entry: 130005, Stop: 129900, Target: 130300, Contracts: 1}}
	closed, _ := b.Close(ctx, pos, tick)
	if closed.Price != 129990 {
		t.Errorf("close = %+v; want the bid less slippage", closed)
	}
	if _, _, ok, _ := b.Exited(ctx, pos, tick); ok {
		t.Error("exited between stop and target")
	}
	fill, why, ok, _ := b.Exited(ctx, pos, market.Tick{At: at, Bid: 130300, Ask: 130305})
	if !ok || why != trade.ExitTarget || fill.Price != 130300 {
		t.Errorf("target = %+v %s %v", fill, why, ok)
	}
	if n, _ := b.Positions(ctx, "WING27"); n != 0 {
		t.Errorf("Positions() = %d", n)
	}
}

func TestAnAddFillsOnTheSideOfThePositionWithSlippage(t *testing.T) {
	b := simbroker.New(5)
	tick := market.Tick{At: at, Last: 130100, Bid: 130095, Ask: 130100}
	long := trade.Position{ID: "sim-1", Plan: risk.Plan{Side: signal.Long, Entry: 130000, Stop: 129900, Contracts: 1}}
	fill, err := b.Add(context.Background(), long, 1, 129900, tick)
	if err != nil || fill.Price != 130105 || fill.ID != "sim-1" || !fill.At.Equal(at) {
		t.Errorf("long add = %+v, %v; want the ask plus slippage", fill, err)
	}
	short := trade.Position{ID: "sim-2", Plan: risk.Plan{Side: signal.Short, Entry: 130200, Stop: 130300, Contracts: 1}}
	if fill, _ := b.Add(context.Background(), short, 1, 130300, tick); fill.Price != 130090 {
		t.Errorf("short add = %+v; want the bid less slippage", fill)
	}
}
