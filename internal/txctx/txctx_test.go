package txctx_test

import (
	"errors"
	"testing"

	"github.com/adirkuhn/b3core/internal/txctx"
)

func TestFromContextWithoutTransaction(t *testing.T) {
	tx, err := txctx.FromContext(t.Context())
	if tx != nil || !errors.Is(err, txctx.ErrNoTransaction) {
		t.Errorf("FromContext() = %v, %v, want nil, ErrNoTransaction", tx, err)
	}
}

func TestFromContextWithNilTransaction(t *testing.T) {
	tx, err := txctx.FromContext(txctx.With(t.Context(), nil))
	if tx != nil || !errors.Is(err, txctx.ErrNoTransaction) {
		t.Errorf("FromContext() = %v, %v, want nil, ErrNoTransaction", tx, err)
	}
}
