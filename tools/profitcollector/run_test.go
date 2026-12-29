package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"
)

type fakeFeed struct {
	subscribed []string
	updates    []Update
	closed     bool
}

func (f *fakeFeed) Subscribe(ticker string) error {
	f.subscribed = append(f.subscribed, ticker)
	return nil
}

func (f *fakeFeed) Unsubscribe(ticker string) error {
	f.subscribed = slices.DeleteFunc(f.subscribed, func(t string) bool { return t == ticker })
	return nil
}

func (f *fakeFeed) Poll(time.Duration) ([]Update, error) {
	out := f.updates
	f.updates = nil
	return out, nil
}

func (f *fakeFeed) Close() { f.closed = true }

type b3core struct {
	tickers, weekly, focus []string
	focusStatus            int
	pushes                 [][]map[string]any
	status                 int
}

func (b *b3core) server(t *testing.T) *Client {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/realtime/focus":
			if b.focusStatus != 0 {
				w.WriteHeader(b.focusStatus)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"shares": b.focus, "options": []string{}})
			return
		case r.Method == http.MethodGet:
			_ = json.NewEncoder(w).Encode(map[string]any{"tickers": b.tickers, "options": []string{}, "weekly": b.weekly})
			return
		}
		var body struct {
			Quotes []map[string]any `json:"quotes"`
		}
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &body)
		b.pushes = append(b.pushes, body.Quotes)
		if b.status != 0 {
			w.Header().Set("Retry-After", "30")
			w.WriteHeader(b.status)
			return
		}
		_, _ = w.Write([]byte(`{"kept":1,"ignored":0}`))
	}))
	t.Cleanup(s.Close)
	c, err := NewClient(s.URL, key, s.Client())
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func runner(t *testing.T, b *b3core, feed Feed) *Runner {
	return &Runner{Feed: feed, Client: b.server(t), Book: NewBook(), Chain: true, Log: slog.New(slog.DiscardHandler), WeeklyEvery: 5 * time.Minute}
}

func tickersOf(push []map[string]any) []string {
	var out []string
	for _, q := range push {
		out = append(out, q["ticker"].(string))
	}
	return out
}

func TestTheRunnerSendsTheFixedTickersEveryFiveMinutes(t *testing.T) {
	b := &b3core{tickers: []string{"PETR4", "PETRA359"}}
	feed := &fakeFeed{}
	r := runner(t, b, feed)
	if err := r.Step(t.Context(), at); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(feed.subscribed, []string{"PETR4", "PETRA359"}) {
		t.Errorf("subscribed %v", feed.subscribed)
	}
	feed.updates = []Update{{"PETR4", "ULT", 41.14}, {"PETRA359", "OCP", 7.66}}
	if err := r.Step(t.Context(), at.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if len(b.pushes) != 1 || len(b.pushes[0]) != 2 {
		t.Fatalf("pushes = %v", b.pushes)
	}
	// Nothing more before five minutes; then what changed, and the rest again
	// so that b3core keeps it fresh.
	feed.updates = []Update{{"PETR4", "ULT", 41.15}}
	_ = r.Step(t.Context(), at.Add(time.Minute))
	if len(b.pushes) != 1 {
		t.Errorf("a push before its time: %d", len(b.pushes))
	}
	_ = r.Step(t.Context(), at.Add(5*time.Minute+2*time.Second))
	if len(b.pushes) != 2 || len(b.pushes[1]) != 2 || b.pushes[1][0]["last"] != 41.15 {
		t.Errorf("the second push = %v", b.pushes)
	}
	// After ten minutes the list is read again.
	b.tickers = []string{"PETR4"}
	_ = r.Step(t.Context(), at.Add(11*time.Minute))
	if !slices.Equal(feed.subscribed, []string{"PETR4"}) {
		t.Errorf("after the list changed: %v", feed.subscribed)
	}
}

func TestTheRunnerSendsTheFocusEveryFiveSeconds(t *testing.T) {
	b := &b3core{tickers: []string{"PETR4"}, focus: []string{"BOVA11"}}
	feed := &fakeFeed{}
	r := runner(t, b, feed)
	_ = r.Step(t.Context(), at)
	if !slices.Contains(feed.subscribed, "BOVA11") {
		t.Fatalf("subscribed %v", feed.subscribed)
	}
	feed.updates = []Update{{"PETR4", "ULT", 41.14}, {"BOVA11", "ULT", 150.1}}
	_ = r.Step(t.Context(), at.Add(time.Second))
	feed.updates = []Update{{"PETR4", "ULT", 41.2}, {"BOVA11", "ULT", 150.2}}
	_ = r.Step(t.Context(), at.Add(3*time.Second))
	n := len(b.pushes)
	_ = r.Step(t.Context(), at.Add(7*time.Second))
	if len(b.pushes) != n+1 || !slices.Equal(tickersOf(b.pushes[n]), []string{"BOVA11"}) || b.pushes[n][0]["last"] != 150.2 {
		t.Fatalf("the focus five seconds later = %v", b.pushes)
	}
	// When the page closes, the focus goes.
	b.focus = nil
	_ = r.Step(t.Context(), at.Add(13*time.Second))
	if slices.Contains(feed.subscribed, "BOVA11") || !slices.Contains(feed.subscribed, "PETR4") {
		t.Errorf("after the focus ended: %v", feed.subscribed)
	}
}

func TestTheRunnerKeepsGoingWhenB3coreHasNoFocus(t *testing.T) {
	b := &b3core{tickers: []string{"PETR4"}, focusStatus: 404}
	feed := &fakeFeed{updates: []Update{{"PETR4", "ULT", 41.14}}}
	r := runner(t, b, feed)
	if err := r.Step(t.Context(), at); err != nil {
		t.Fatalf("an older b3core: %v", err)
	}
	_ = r.Step(t.Context(), at.Add(time.Second))
	if len(b.pushes) != 1 {
		t.Errorf("pushes = %v", b.pushes)
	}
}

func TestTheWeekliesTakeTurnsOfTwoHundred(t *testing.T) {
	b := &b3core{tickers: []string{"PETR4"}}
	for i := 1; i <= 250; i++ {
		b.weekly = append(b.weekly, fmt.Sprintf("PETRA%dW1", i))
	}
	feed := &fakeFeed{}
	r := runner(t, b, feed)
	_ = r.Step(t.Context(), at)
	if len(feed.subscribed) != 201 || !slices.Contains(feed.subscribed, "PETRA1W1") {
		t.Fatalf("the first turn subscribed %d", len(feed.subscribed))
	}
	feed.updates = []Update{{"PETRA1W1", "OCP", 0.31}}
	_ = r.Step(t.Context(), at.Add(time.Second))
	n := len(b.pushes)
	_ = r.Step(t.Context(), at.Add(11*time.Second))
	if len(b.pushes) != n+1 || !slices.Equal(tickersOf(b.pushes[n]), []string{"PETRA1W1"}) || b.pushes[n][0]["fresh_for"] != 600.0 {
		t.Fatalf("the first turn pushed %v", b.pushes[n:])
	}
	if len(feed.subscribed) != 51 || slices.Contains(feed.subscribed, "PETRA1W1") {
		t.Errorf("the second turn subscribed %d", len(feed.subscribed))
	}
	_ = r.Step(t.Context(), at.Add(22*time.Second))
	_ = r.Step(t.Context(), at.Add(time.Minute))
	if len(feed.subscribed) != 1 {
		t.Errorf("between rounds subscribed %v", feed.subscribed)
	}
	_ = r.Step(t.Context(), at.Add(5*time.Minute+time.Second))
	if len(feed.subscribed) != 201 {
		t.Errorf("the next round subscribed %d", len(feed.subscribed))
	}
}

func TestTheCollectorNeverFollowsMoreThanItsBound(t *testing.T) {
	b := &b3core{}
	for i := 1; i <= 1400; i++ {
		b.tickers = append(b.tickers, fmt.Sprintf("PETRA%d", i))
	}
	for i := 1; i <= 400; i++ {
		b.weekly = append(b.weekly, fmt.Sprintf("VALEA%dW1", i))
	}
	b.focus = []string{"BOVA11", "ITUB4", "BBAS3"}
	for i := 1; i <= 400; i++ {
		b.focus = append(b.focus, fmt.Sprintf("BOVAA%d", i))
	}
	feed := &fakeFeed{}
	r := runner(t, b, feed)
	_ = r.Step(t.Context(), at)
	if len(feed.subscribed) > maxTickers {
		t.Errorf("subscribed %d", len(feed.subscribed))
	}
}

func TestTheRunnerWaitsLongerAfterEachFailure(t *testing.T) {
	b := &b3core{tickers: []string{"PETR4"}, status: 503}
	feed := &fakeFeed{updates: []Update{{"PETR4", "ULT", 41.14}}}
	r := runner(t, b, feed)
	_ = r.Step(t.Context(), at) // subscribes, applies and pushes
	now := at
	for range 3 {
		now = now.Add(time.Second)
		_ = r.Step(t.Context(), now)
	}
	if len(b.pushes) != 1 {
		t.Fatalf("pushes while b3core is busy: %d", len(b.pushes))
	}
	_ = r.Step(t.Context(), at.Add(31*time.Second)) // after Retry-After
	if len(b.pushes) != 2 {
		t.Fatalf("pushes after Retry-After: %d", len(b.pushes))
	}
	b.status = 500
	_ = r.Step(t.Context(), at.Add(62*time.Second))
	_ = r.Step(t.Context(), at.Add(62*time.Second+59*time.Second))
	if len(b.pushes) != 3 {
		t.Errorf("the backoff grows: %d pushes", len(b.pushes))
	}
	b.status = 0
	_ = r.Step(t.Context(), at.Add(62*time.Second+61*time.Second))
	if len(b.pushes) != 4 || len(b.pushes[3]) != 1 {
		t.Errorf("the failed quote is sent again: %v", b.pushes)
	}
	b.status = 403
	feed.updates = []Update{{"PETR4", "ULT", 41.2}}
	if err := r.Step(t.Context(), at.Add(10*time.Minute)); !errors.Is(err, ErrRefused) {
		t.Errorf("a refused key stops the runner: %v", err)
	}
}
