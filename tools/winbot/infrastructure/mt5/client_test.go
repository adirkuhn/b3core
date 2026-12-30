package mt5_test

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/adirkuhn/b3core/tools/winbot/infrastructure/mt5"
)

// fakeBridge answers requests by op with a function.
func fakeBridge(t *testing.T, answer func(req map[string]any) (any, string)) *mt5.Client {
	t.Helper()
	reqR, reqW := io.Pipe()
	ansR, ansW := io.Pipe()
	go func() {
		scan := bufio.NewScanner(reqR)
		for scan.Scan() {
			var req map[string]any
			_ = json.Unmarshal(scan.Bytes(), &req)
			result, errText := answer(req)
			out := map[string]any{"id": req["id"], "ok": errText == "", "result": result, "error": errText}
			if req["op"] == "stale" {
				// An answer to an older request comes first.
				line, _ := json.Marshal(map[string]any{"id": -1, "ok": true, "result": "old"})
				_, _ = ansW.Write(append(line, '\n'))
			}
			line, _ := json.Marshal(out)
			_, _ = ansW.Write(append(line, '\n'))
		}
		ansW.Close()
	}()
	t.Cleanup(func() { reqW.Close() })
	return mt5.NewClient(ansR, reqW, time.Second)
}

func TestCall(t *testing.T) {
	c := fakeBridge(t, func(req map[string]any) (any, string) {
		switch req["op"] {
		case "echo", "stale":
			return req["symbol"], ""
		}
		return nil, "unknown op"
	})
	var got string
	if err := c.Call(context.Background(), "echo", map[string]any{"symbol": "WING27"}, &got); err != nil || got != "WING27" {
		t.Fatalf("Call() = %q, %v", got, err)
	}
	if err := c.Call(context.Background(), "stale", map[string]any{"symbol": "X"}, &got); err != nil || got != "X" {
		t.Fatalf("stale Call() = %q, %v", got, err)
	}
	err := c.Call(context.Background(), "nope", nil, nil)
	if err == nil || !strings.Contains(err.Error(), "unknown op") {
		t.Errorf("Call(nope) error = %v", err)
	}
}

func TestCallWhenTheBridgeStops(t *testing.T) {
	r, w := io.Pipe()
	c := mt5.NewClient(strings.NewReader(""), w, time.Second)
	go func() { _, _ = io.Copy(io.Discard, r) }()
	if err := c.Call(context.Background(), "hello", nil, nil); !errors.Is(err, mt5.ErrBridgeGone) {
		t.Errorf("Call() error = %v, want ErrBridgeGone", err)
	}
}

func TestCallTimesOut(t *testing.T) {
	ansR, _ := io.Pipe()
	r, w := io.Pipe()
	go func() { _, _ = io.Copy(io.Discard, r) }()
	c := mt5.NewClient(ansR, w, 50*time.Millisecond)
	if err := c.Call(context.Background(), "hello", nil, nil); err == nil || !strings.Contains(err.Error(), "did not answer") {
		t.Errorf("Call() error = %v", err)
	}
}
