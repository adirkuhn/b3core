package main

import (
	"encoding/json"
	"errors"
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
	tickers []string
	pushes  [][]map[string]any
	status  int
}

func (b *b3core) server(t *testing.T) *Client {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			_ = json.NewEncoder(w).Encode(map[string]any{"tickers": b.tickers, "options": []string{}})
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
	return &Runner{Feed: feed, Client: b.server(t), Book: NewBook(), Chain: true, Log: slog.New(slog.DiscardHandler)}
}

func TestTheRunnerSubscribesWhatB3coreListsAndSendsWhatChanged(t *testing.T) {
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
	// Nothing more before fifteen seconds, and nothing that did not change.
	feed.updates = []Update{{"PETR4", "ULT", 41.15}}
	_ = r.Step(t.Context(), at.Add(10*time.Second))
	if len(b.pushes) != 1 {
		t.Errorf("a push before its time: %d", len(b.pushes))
	}
	_ = r.Step(t.Context(), at.Add(17*time.Second))
	if len(b.pushes) != 2 || len(b.pushes[1]) != 1 || b.pushes[1][0]["last"] != 41.15 {
		t.Errorf("the second push = %v", b.pushes)
	}
	// After ten minutes the list is read again.
	b.tickers = []string{"PETR4"}
	_ = r.Step(t.Context(), at.Add(11*time.Minute))
	if !slices.Equal(feed.subscribed, []string{"PETR4"}) {
		t.Errorf("after the list changed: %v", feed.subscribed)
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
