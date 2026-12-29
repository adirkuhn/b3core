package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const key = "b3k_test"

func TestTheAddressOfB3coreUsesHTTPS(t *testing.T) {
	for url, ok := range map[string]bool{
		"https://b3core.example.com":       true,
		"https://b3core.example.com/":      true,
		"http://localhost:8080":            true,
		"http://127.0.0.1:18080":           true,
		"http://b3core.example.com":        false,
		"https://user:pass@b3.example.com": false,
		"https://b3.example.com/?x=1":      false,
		"ftp://b3.example.com":             false,
		"https://":                         false,
	} {
		if _, err := NewClient(url, key, http.DefaultClient); (err == nil) != ok {
			t.Errorf("%s: %v", url, err)
		}
	}
}

func TestTheClientReadsTheTickersAndPushesTheQuotes(t *testing.T) {
	var pushed map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+key {
			w.WriteHeader(401)
			return
		}
		switch r.Method + " " + r.URL.Path {
		case "GET /api/v1/realtime/tickers":
			if r.URL.Query().Get("chain") != "true" {
				t.Errorf("chain = %q", r.URL.RawQuery)
			}
			_, _ = w.Write([]byte(`{"tickers":["PETR4","VALE3","x\";DROP"],"options":["PETRA359","PETR4","BOVA",""],"weekly":["PETRA41W2","bad","PETRA359"]}`))
		case "GET /api/v1/realtime/focus":
			_, _ = w.Write([]byte(`{"shares":["BOVA11"],"options":["BOVAA150","BOVAM150W1","x;y"]}`))
		case "POST /api/v1/realtime/quotes":
			if r.Header.Get("Content-Type") != "application/json" {
				t.Errorf("content type %q", r.Header.Get("Content-Type"))
			}
			_ = json.NewDecoder(r.Body).Decode(&pushed)
			_, _ = w.Write([]byte(`{"kept":1,"ignored":0}`))
		default:
			w.WriteHeader(404)
		}
	}))
	defer server.Close()
	c, err := NewClient(strings.Replace(server.URL, "127.0.0.1", "localhost", 1), key, server.Client())
	if err != nil {
		t.Fatal(err)
	}
	lists, err := c.Tickers(t.Context(), true)
	if err != nil || strings.Join(lists.Fixed, ",") != "PETR4,PETRA359,VALE3" || strings.Join(lists.Weekly, ",") != "PETRA41W2" {
		t.Fatalf("Tickers() = %+v, %v", lists, err)
	}
	focus, err := c.Focus(t.Context())
	if err != nil || strings.Join(focus, ",") != "BOVA11,BOVAA150,BOVAM150W1" {
		t.Fatalf("Focus() = %v, %v", focus, err)
	}
	got, err := c.Push(t.Context(), []Quote{{Ticker: "PETR4", Last: new(41.14), QuotedAt: at}, {Ticker: "PETRA41W2", Bid: new(0.5), QuotedAt: at, FreshFor: 600}})
	if err != nil || got.Kept != 1 {
		t.Fatalf("Push() = %+v, %v", got, err)
	}
	quotes := pushed["quotes"].([]any)
	if pushed["source"] != "profit" || len(quotes) != 2 || quotes[0].(map[string]any)["bid"] != nil ||
		quotes[0].(map[string]any)["quoted_at"] != "2026-12-28T15:00:00Z" {
		t.Errorf("pushed %v", pushed)
	}
	// fresh_for goes only with a quote of a round.
	if _, sent := quotes[0].(map[string]any)["fresh_for"]; sent || quotes[1].(map[string]any)["fresh_for"] != 600.0 {
		t.Errorf("pushed %v", pushed)
	}
}

func TestTheClientWaitsWhenB3coreIsBusyAndStopsWhenTheKeyIsRefused(t *testing.T) {
	status, after := 503, "15"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if after != "" {
			w.Header().Set("Retry-After", after)
		}
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(`{"code":"SERVICE_BUSY","detail":"Bearer b3k_test"}`))
	}))
	defer server.Close()
	c, _ := NewClient(server.URL, key, server.Client())
	_, err := c.Push(t.Context(), []Quote{{Ticker: "PETR4", QuotedAt: at}})
	var wait *WaitError
	if !errors.As(err, &wait) || wait.After != 15*time.Second {
		t.Fatalf("busy: %v", err)
	}
	status, after = 429, ""
	if _, err := c.Push(t.Context(), []Quote{{Ticker: "PETR4", QuotedAt: at}}); !errors.As(err, &wait) || wait.After != time.Minute {
		t.Errorf("rate limited without Retry-After: %v", err)
	}
	status = 403
	_, err = c.Push(t.Context(), []Quote{{Ticker: "PETR4", QuotedAt: at}})
	if !errors.Is(err, ErrRefused) || !strings.Contains(err.Error(), "403") || strings.Contains(err.Error(), key) {
		t.Errorf("refused: %v", err)
	}
}

func TestARefusedPushNamesTheQuote(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(400)
		_, _ = w.Write([]byte(`{"code":"INVALID_QUOTES","errors":[{"field":"quotes[1].bid","code":"INVALID_PRICE"}]}`))
	}))
	defer server.Close()
	c, _ := NewClient(server.URL, key, server.Client())
	_, err := c.Push(t.Context(), []Quote{{Ticker: "PETR4", QuotedAt: at}, {Ticker: "PETRA1W1", QuotedAt: at}})
	if !errors.Is(err, ErrRefused) || !strings.Contains(err.Error(), "PETRA1W1 bid INVALID_PRICE") {
		t.Errorf("refused: %v", err)
	}
}
