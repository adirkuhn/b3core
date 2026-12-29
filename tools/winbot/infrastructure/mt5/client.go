// Package mt5 reads the market from MetaTrader 5 and sends orders to it
// through the bridge program, which the bot starts and speaks JSON lines with
// on its standard input and output.
package mt5

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os/exec"
	"sync"
	"time"
)

// Caller sends one request to the bridge.
type Caller interface {
	Call(ctx context.Context, op string, args map[string]any, out any) error
}

// Client speaks with the bridge, one request at a time.
type Client struct {
	mu      sync.Mutex
	w       io.Writer
	lines   chan []byte
	done    chan struct{}
	next    int64
	timeout time.Duration
	closer  func() error
}

// ErrBridgeGone means the bridge program stopped.
var ErrBridgeGone = errors.New("the MetaTrader 5 bridge stopped")

// NewClient speaks with a bridge over a reader and a writer.
func NewClient(r io.Reader, w io.Writer, timeout time.Duration) *Client {
	c := &Client{w: w, lines: make(chan []byte, 16), done: make(chan struct{}), timeout: timeout, closer: func() error { return nil }}
	go func() {
		defer close(c.done)
		scan := bufio.NewScanner(r)
		scan.Buffer(make([]byte, 64*1024), 16<<20)
		for scan.Scan() {
			c.lines <- append([]byte(nil), scan.Bytes()...)
		}
	}()
	return c
}

// Start runs the bridge with python. With live false the bridge refuses
// every order.
func Start(python, script string, live bool, timeout time.Duration, log *slog.Logger) (*Client, error) {
	cmd := exec.Command(python, bridgeArgs(script, live)...)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start the bridge: %w", err)
	}
	go func() {
		scan := bufio.NewScanner(stderr)
		for scan.Scan() {
			log.Warn("bridge", "line", scan.Text())
		}
	}()
	c := NewClient(stdout, stdin, timeout)
	c.closer = func() error {
		_ = stdin.Close()
		wait := make(chan error, 1)
		go func() { wait <- cmd.Wait() }()
		select {
		case err := <-wait:
			return err
		case <-time.After(5 * time.Second):
			return cmd.Process.Kill()
		}
	}
	return c, nil
}

// bridgeArgs runs python isolated (-I): no PYTHON variables, no user site and
// not the folder of the script on the path.
func bridgeArgs(script string, live bool) []string {
	args := []string{"-I", script}
	if live {
		args = append(args, "--live")
	}
	return args
}

// Close stops the bridge.
func (c *Client) Close() error { return c.closer() }

type answer struct {
	ID     *int64          `json:"id"`
	OK     bool            `json:"ok"`
	Result json.RawMessage `json:"result"`
	Error  string          `json:"error"`
}

// Call sends a request and waits for its answer. Answers to requests that
// timed out are dropped.
func (c *Client) Call(ctx context.Context, op string, args map[string]any, out any) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.next++
	id := c.next
	req := map[string]any{"id": id, "op": op}
	for k, v := range args {
		req[k] = v
	}
	line, err := json.Marshal(req)
	if err != nil {
		return err
	}
	if _, err := c.w.Write(append(line, '\n')); err != nil {
		return fmt.Errorf("%s: %w: %v", op, ErrBridgeGone, err)
	}
	timer := time.NewTimer(c.timeout)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timer.C:
			return fmt.Errorf("%s: the bridge did not answer in %s", op, c.timeout)
		case <-c.done:
			return fmt.Errorf("%s: %w", op, ErrBridgeGone)
		case raw := <-c.lines:
			var a answer
			if err := json.Unmarshal(raw, &a); err != nil {
				return fmt.Errorf("%s: bad answer: %w", op, err)
			}
			if a.ID == nil || *a.ID != id {
				continue
			}
			if !a.OK {
				return fmt.Errorf("%s: %s", op, a.Error)
			}
			if out == nil {
				return nil
			}
			if err := json.Unmarshal(a.Result, out); err != nil {
				return fmt.Errorf("%s: bad result: %w", op, err)
			}
			return nil
		}
	}
}
