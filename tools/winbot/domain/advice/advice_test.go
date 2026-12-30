package advice_test

import (
	"testing"

	"github.com/adirkuhn/b3core/tools/winbot/domain/advice"
	"github.com/adirkuhn/b3core/tools/winbot/domain/signal"
)

func TestConcur(t *testing.T) {
	tests := []struct {
		name   string
		advice advice.Advice
		want   bool
	}{
		{"same way, confident", advice.Advice{Direction: signal.Long, Confidence: 85}, true},
		{"at the minimum", advice.Advice{Direction: signal.Long, Confidence: 80}, true},
		{"not confident", advice.Advice{Direction: signal.Long, Confidence: 79}, false},
		{"the other way", advice.Advice{Direction: signal.Short, Confidence: 95}, false},
		{"stay out", advice.Advice{Direction: signal.None, Confidence: 95}, false},
		{"out of range", advice.Advice{Direction: signal.Long, Confidence: 101}, false},
	}
	for _, tt := range tests {
		ok, reason := advice.Concur(signal.Long, tt.advice, 80)
		if ok != tt.want {
			t.Errorf("%s: Concur() = %v (%s), want %v", tt.name, ok, reason, tt.want)
		}
		if reason == "" {
			t.Errorf("%s: no reason", tt.name)
		}
	}
}
