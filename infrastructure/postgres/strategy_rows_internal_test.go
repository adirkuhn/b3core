package postgres

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"github.com/adirkuhn/b3core/domain/strategy"
)

// TestLaterLegsAreStored: a leg that expires later keeps what values it at
// the near expiry.
func TestLaterLegsAreStored(t *testing.T) {
	legs := strategy.Position{
		{Side: strategy.Sell, Instrument: strategy.Put, Ticker: "ABCDM40", Strike: 40, Price: 1.1, Quantity: 2},
		{Side: strategy.Buy, Instrument: strategy.Put, Ticker: "ABCDN41", Strike: 41, Price: 2, Quantity: 1,
			Later: &strategy.Later{Expiry: time.Date(2027, 2, 19, 0, 0, 0, 0, time.UTC), Years: 0.1, Volatility: 0.3, Rate: 0.128}},
	}
	data, err := json.Marshal(legRows(legs))
	if err != nil {
		t.Fatal(err)
	}
	got, err := parseLegs(data)
	if err != nil || !reflect.DeepEqual(got, legs) {
		t.Errorf("read back %+v, %v from %s", got, err, data)
	}
}
