package journal_test

import (
	"errors"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/journal"
	"github.com/adirkuhn/b3core/domain/strategy"
)

var (
	friday  = calendar.Date(2026, 12, 18)
	monday  = calendar.Date(2026, 12, 21)
	tuesday = calendar.Date(2026, 12, 22)
)

func suggestion() strategy.Suggestion {
	return strategy.Suggestion{ID: uuid.New(), UserID: uuid.New(), Date: friday,
		Key:  strategy.Key{Underlying: "ABCD4", Structure: strategy.BullPutSpread},
		Idea: strategy.Idea{Structure: strategy.BullPutSpread, Expiry: calendar.Date(2027, 1, 15)}}
}

func TestOpenAndClose(t *testing.T) {
	s := suggestion()
	trade, err := journal.OpenTrade(s, journal.Entry{Quantity: 100, Price: -0.5, Day: monday, Notes: "n"}, monday, time.Now())
	if err != nil || trade.SuggestionID != s.ID || trade.UserID != s.UserID || trade.Structure != strategy.BullPutSpread || trade.Underlying != "ABCD4" {
		t.Fatalf("trade = %+v, %v", trade, err)
	}
	if _, closed := trade.Profit(); closed {
		t.Error("an open trade has no profit")
	}
	if err := trade.Close(journal.Exit{Price: -0.2, Day: tuesday, Reason: journal.Target}, tuesday); err != nil {
		t.Fatal(err)
	}
	if profit, closed := trade.Profit(); !closed || math.Abs(profit-30) > 1e-9 {
		t.Errorf("received 0.50 and paid 0.20 for 100 units: %v", profit)
	}
	if err := trade.Close(journal.Exit{Day: tuesday, Reason: journal.Manual}, tuesday); !errors.Is(err, journal.ErrClosed) {
		t.Errorf("closed twice: %v", err)
	}
}

func TestInvalidEntries(t *testing.T) {
	for name, tt := range map[string]struct {
		entry journal.Entry
		want  error
	}{
		"no quantity":  {journal.Entry{Day: monday}, journal.ErrInvalidQuantity},
		"too many":     {journal.Entry{Day: monday, Quantity: journal.MaxQuantity + 1}, journal.ErrInvalidQuantity},
		"NaN":          {journal.Entry{Day: monday, Quantity: 1, Price: math.NaN()}, journal.ErrInvalidPrice},
		"huge":         {journal.Entry{Day: monday, Quantity: 1, Price: -2e6}, journal.ErrInvalidPrice},
		"before":       {journal.Entry{Day: friday.AddDate(0, 0, -1), Quantity: 1}, journal.ErrInvalidDay},
		"future":       {journal.Entry{Day: tuesday, Quantity: 1}, journal.ErrInvalidDay},
		"long notes":   {journal.Entry{Day: monday, Quantity: 1, Notes: strings.Repeat("é", 1001)}, journal.ErrNotesTooLong},
		"longest note": {journal.Entry{Day: monday, Quantity: 1, Notes: strings.Repeat("é", 1000)}, nil},
	} {
		if _, err := journal.OpenTrade(suggestion(), tt.entry, monday, time.Now()); !errors.Is(err, tt.want) {
			t.Errorf("%s: %v, want %v", name, err, tt.want)
		}
	}
}

func TestInvalidExits(t *testing.T) {
	for name, tt := range map[string]struct {
		exit journal.Exit
		want error
	}{
		"price":  {journal.Exit{Price: math.Inf(1), Day: tuesday, Reason: journal.Stop}, journal.ErrInvalidPrice},
		"early":  {journal.Exit{Day: friday, Reason: journal.Stop}, journal.ErrInvalidDay},
		"future": {journal.Exit{Day: tuesday.AddDate(0, 0, 1), Reason: journal.Stop}, journal.ErrInvalidDay},
		"reason": {journal.Exit{Day: tuesday, Reason: "boredom"}, journal.ErrInvalidReason},
	} {
		trade := journal.Trade{OpenedOn: monday}
		if err := trade.Close(tt.exit, tuesday); !errors.Is(err, tt.want) || trade.Exit != nil {
			t.Errorf("%s: %v, want %v", name, err, tt.want)
		}
	}
}
