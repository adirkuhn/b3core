package observability_test

import (
	"errors"
	"testing"
	"time"

	"github.com/adirkuhn/b3core/domain/observability"
)

type transition func(observability.DeadLetter, time.Time) (observability.DeadLetter, error)

var transitions = map[observability.Status]transition{
	observability.StatusRetried:  observability.DeadLetter.Retry,
	observability.StatusArchived: observability.DeadLetter.Archive,
}

func TestOpenDeadLetterCanBeResolved(t *testing.T) {
	at := time.Now()
	for want, resolve := range transitions {
		got, err := resolve(observability.DeadLetter{Status: observability.StatusOpen}, at)
		if err != nil || got.Status != want || !got.ResolvedAt.Equal(at) {
			t.Errorf("%s: got %+v, %v", want, got, err)
		}
	}
}

func TestResolvedDeadLetterCannotChange(t *testing.T) {
	for _, status := range []observability.Status{observability.StatusRetried, observability.StatusArchived} {
		for name, resolve := range transitions {
			if _, err := resolve(observability.DeadLetter{Status: status}, time.Now()); !errors.Is(err, observability.ErrAlreadyResolved) {
				t.Errorf("%s to %s: error = %v, want ErrAlreadyResolved", status, name, err)
			}
		}
	}
}
