package mt5

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"
)

// A bridge that dies at the start tells why, not only that it stopped.
func TestBridgeGoneTellsTheLastError(t *testing.T) {
	stderr := strings.NewReader("Traceback (most recent call last):\nModuleNotFoundError: No module named 'MetaTrader5'\n")
	r, w := io.Pipe()
	go func() { _, _ = io.Copy(io.Discard, r) }()
	c := newClient(strings.NewReader(""), w, stderr, time.Second, nil)
	err := c.Call(context.Background(), "hello", nil, nil)
	if !errors.Is(err, ErrBridgeGone) {
		t.Fatalf("Call() error = %v, want ErrBridgeGone", err)
	}
	for _, want := range []string{"No module named 'MetaTrader5'", "pip install MetaTrader5", "mt5.python"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q has no %q", err, want)
		}
	}
}

// The bridge tells why it could not reach the terminal in an answer with no
// id before it stops; that reason must reach the trader.
func TestBridgeGoneTellsItsOwnReason(t *testing.T) {
	stdout := strings.NewReader(`{"id": null, "ok": false, "error": "terminal not found: (-6, 'Terminal: Authorization failed')"}` + "\n")
	r, w := io.Pipe()
	go func() { _, _ = io.Copy(io.Discard, r) }()
	c := newClient(stdout, w, strings.NewReader(""), time.Second, nil)
	err := c.Call(context.Background(), "hello", nil, nil)
	if !errors.Is(err, ErrBridgeGone) || !strings.Contains(err.Error(), "Authorization failed") {
		t.Errorf("Call() error = %v", err)
	}
}
