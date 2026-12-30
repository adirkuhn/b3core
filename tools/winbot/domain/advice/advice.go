// Package advice holds the opinion of an AI model on a trade. The model only
// advises: it can stop a trade, never open, size or move one.
package advice

import (
	"fmt"

	"github.com/adirkuhn/b3core/tools/winbot/domain/signal"
)

// Advice is the answer of a model.
type Advice struct {
	Direction signal.Direction
	// Confidence is from 0 to 100.
	Confidence int
	Reasons    string
	Model      string
}

// Concur tells whether the advice backs a trade the signs agree on.
func Concur(side signal.Direction, a Advice, minConfidence int) (bool, string) {
	switch {
	case a.Confidence < 0 || a.Confidence > 100:
		return false, fmt.Sprintf("confidence %d is out of 0 to 100", a.Confidence)
	case a.Direction != side:
		return false, fmt.Sprintf("the advisor says %s, the signs say %s", a.Direction, side)
	case a.Confidence < minConfidence:
		return false, fmt.Sprintf("confidence %d%% is under %d%%", a.Confidence, minConfidence)
	}
	return true, fmt.Sprintf("the advisor backs %s at %d%%", side, a.Confidence)
}
