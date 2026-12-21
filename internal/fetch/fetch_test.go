package fetch_test

import (
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/adirkuhn/b3core/internal/fetch"
)

func TestGet(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/ok", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("12345")) })
	mux.HandleFunc("/large", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("123456")) })
	mux.HandleFunc("/broken", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(500) })
	mux.HandleFunc("/away", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/ok", http.StatusFound) })
	mux.HandleFunc("/slow", func(_ http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
		}
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	client := fetch.New(200*time.Millisecond, 5)

	if got, err := client.Get(t.Context(), server.URL+"/ok"); string(got) != "12345" || err != nil {
		t.Errorf("ok: %q, %v", got, err)
	}
	if _, err := client.Get(t.Context(), server.URL+"/large"); !errors.Is(err, fetch.ErrTooLarge) {
		t.Errorf("large: %v", err)
	}
	if _, err := client.Get(t.Context(), server.URL+"/nope"); !errors.Is(err, fetch.ErrNotFound) {
		t.Errorf("missing: %v", err)
	}
	for path, want := range map[string]string{"/broken": "status 500", "/away": "status 302", "/slow": "Timeout"} {
		if _, err := client.Get(t.Context(), server.URL+path); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %s", path, err, want)
		}
	}
}

func TestSaveLimitsTheSize(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("12345")) }))
	defer server.Close()
	var out bytes.Buffer
	if size, err := fetch.New(time.Second, 5).Save(t.Context(), server.URL, &out); err != nil || size != 5 || out.String() != "12345" {
		t.Errorf("Save() = %d, %v, %q", size, err, out.String())
	}
	if _, err := fetch.New(time.Second, 4).Save(t.Context(), server.URL, &out); !errors.Is(err, fetch.ErrTooLarge) {
		t.Errorf("error = %v", err)
	}
}
