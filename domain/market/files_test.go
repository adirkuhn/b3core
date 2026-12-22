package market_test

import (
	"testing"
	"time"

	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/market"
)

// B3 answers an empty archive for the days before its files begin.
func TestFirstSession(t *testing.T) {
	for file, want := range map[market.ReferenceFile]time.Time{
		market.PremiumFile: calendar.Date(2016, 11, 4),
		market.PriceReport: calendar.Date(2018, 1, 2),
		market.TradeFile:   {},
	} {
		if got := file.FirstSession(); !got.Equal(want) {
			t.Errorf("%s: %v, want %v", file, got, want)
		}
	}
}
