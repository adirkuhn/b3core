package realtime_test

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/pricing"
	"github.com/adirkuhn/b3core/domain/realtime"
)

func TestTheFocusTakesTheNearestExpiriesAndStrikesWithinItsRange(t *testing.T) {
	near, far := time.Date(2027, 1, 8, 0, 0, 0, 0, time.UTC), time.Date(2027, 1, 15, 0, 0, 0, 0, time.UTC)
	var chain []market.OptionQuote
	for _, expiry := range []time.Time{far, near} {
		suffix := "W2"
		if expiry.Equal(far) {
			suffix = "W3"
		}
		for strike := 30; strike <= 54; strike += 2 {
			chain = append(chain, market.OptionQuote{Ticker: fmt.Sprintf("PETRA%d%s", strike, suffix), Kind: pricing.Call, Expiry: expiry,
				Strike: float64(strike), Spot: 42})
		}
	}
	got := realtime.FocusOptions(chain, 42, 5)
	want := []string{"PETRA42W2", "PETRA40W2", "PETRA44W2", "PETRA38W2", "PETRA46W2"}
	if !slices.Equal(got, want) {
		t.Errorf("FocusOptions() = %v, want %v", got, want)
	}
	all := realtime.FocusOptions(chain, 42, 100)
	for _, ticker := range all {
		if ticker == "PETRA30W2" || ticker == "PETRA52W2" || ticker == "PETRA54W3" {
			t.Errorf("%s is more than 20%% from the spot", ticker)
		}
	}
	// 34 to 50 is within 20% of 42: 9 strikes in each expiry.
	if len(all) != 18 {
		t.Errorf("FocusOptions() took %d: %v", len(all), all)
	}
	if got := realtime.FocusOptions(chain, 0, 5); len(got) != 0 {
		t.Errorf("no spot: %v", got)
	}
}

func TestTheFixedGroupDropsTheFarthestMonthliesFirst(t *testing.T) {
	legs := []string{"PETRA400", "VALEA60"}
	monthly := [][]string{{"PETRA40", "PETRA42"}, {"PETRB40", "PETRB42"}, {"PETRC40"}}
	if got, want := realtime.Fit(legs, monthly, 5), []string{"PETRA40", "PETRA400", "PETRA42", "PETRB40", "VALEA60"}; !slices.Equal(got, want) {
		t.Errorf("Fit() = %v, want %v", got, want)
	}
	if got := realtime.Fit(legs, monthly, 1); !slices.Equal(got, []string{"PETRA400"}) {
		t.Errorf("legs come first: %v", got)
	}
	if got := realtime.Fit([]string{"PETRA40"}, monthly, 100); len(got) != 5 {
		t.Errorf("once each: %v", got)
	}
}
