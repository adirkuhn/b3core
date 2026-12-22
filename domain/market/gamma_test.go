package market_test

import (
	"math"
	"testing"
	"time"

	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/pricing"
)

var (
	gammaDay  = calendar.Date(2026, 12, 18)
	nearMonth = calendar.Date(2027, 1, 15)
	farMonth  = calendar.Date(2027, 2, 19)
)

func held(kind pricing.Kind, strike float64, expiry time.Time, interest int64) market.OptionQuote {
	o := market.OptionQuote{Kind: kind, Strike: strike, Expiry: expiry, Date: gammaDay, Spot: 40, OpenInterest: &interest}
	o.Valuation = new(market.NewValuation(o, 0.3, 0.1365))
	return o
}

func chainWithWalls() []market.OptionQuote {
	return []market.OptionQuote{
		held(pricing.Call, 40, nearMonth, 100), held(pricing.Call, 42, nearMonth, 500), held(pricing.Call, 44, nearMonth, 4000),
		held(pricing.Put, 38, nearMonth, 500), held(pricing.Put, 40, nearMonth, 100), held(pricing.Put, 36, nearMonth, 6000),
		held(pricing.Call, 44, farMonth, 1000), held(pricing.Put, 36, farMonth, 1000),
	}
}

func TestGammaOf(t *testing.T) {
	g, ok := market.GammaOf(40, gammaDay, 0.1365, chainWithWalls())
	if !ok {
		t.Fatal("no levels")
	}
	if g.CallWall != 44 || g.PutWall != 36 {
		t.Errorf("walls = %v and %v", g.CallWall, g.PutWall)
	}
	// The holders of the nearest expiry lose most at 40.
	if g.MaxPain != 40 || !g.MaxPainExpiry.Equal(nearMonth) {
		t.Errorf("max pain = %v on %v", g.MaxPain, g.MaxPainExpiry)
	}
	if g.Flip == nil || *g.Flip <= g.PutWall || *g.Flip >= g.CallWall {
		t.Fatalf("flip = %v", g.Flip)
	}
	// Net exposure changes sign at the flip, and its sign at the spot is the regime.
	chain := chainWithWalls()
	below, above := market.NetGammaAt(*g.Flip-0.2, gammaDay, 0.1365, chain), market.NetGammaAt(*g.Flip+0.2, gammaDay, 0.1365, chain)
	if math.Signbit(below) == math.Signbit(above) {
		t.Errorf("no change of sign around the flip: %v and %v", below, above)
	}
	if g.Net != market.NetGammaAt(40, gammaDay, 0.1365, chain) || g.Containment != (g.Net > 0) {
		t.Errorf("net = %v, containment %v", g.Net, g.Containment)
	}
}

// TestWallsAreOnTheirSide: near the money calls and puts both pile up, so a
// call wall is looked for at or above the price, and a put wall at or below.
func TestWallsAreOnTheirSide(t *testing.T) {
	chain := append(chainWithWalls(), held(pricing.Call, 39, nearMonth, 90000), held(pricing.Put, 41, nearMonth, 90000))
	g, _ := market.GammaOf(40, gammaDay, 0.1365, chain)
	if g.CallWall != 44 || g.PutWall != 36 {
		t.Errorf("walls = %v and %v", g.CallWall, g.PutWall)
	}
	// With no call above the price, the largest call is the wall.
	g, _ = market.GammaOf(50, gammaDay, 0.1365, chain)
	if g.CallWall != 39 {
		t.Errorf("call wall above every strike = %v", g.CallWall)
	}
}

func TestGammaNeedsOpenInterest(t *testing.T) {
	chain := chainWithWalls()
	for i := range chain {
		chain[i].OpenInterest = nil
	}
	if _, ok := market.GammaOf(40, gammaDay, 0.1365, chain); ok {
		t.Error("levels without open interest")
	}
	// An option without a volatility cannot be valued, and is left out.
	chain = chainWithWalls()
	chain[2].Valuation, chain[6].Valuation = nil, nil
	if g, ok := market.GammaOf(40, gammaDay, 0.1365, chain); !ok || g.CallWall != 42 {
		t.Errorf("levels without the valuations of the 44 calls = %+v", g)
	}
}
