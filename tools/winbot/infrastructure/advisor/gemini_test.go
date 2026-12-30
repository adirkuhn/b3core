package advisor_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/adirkuhn/b3core/tools/winbot/domain/signal"
	"github.com/adirkuhn/b3core/tools/winbot/infrastructure/advisor"
)

func geminiServer(t *testing.T, status int, finish, text string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1beta/models/gemini-test:generateContent" || r.URL.RawQuery != "" {
			t.Errorf("path %s query %q", r.URL.Path, r.URL.RawQuery)
		}
		if r.Header.Get("x-goog-api-key") != "g-key" {
			http.Error(w, "bad key", http.StatusForbidden)
			return
		}
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if _, ok := body["generationConfig"]; !ok {
			t.Error("no generationConfig")
		}
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(map[string]any{"candidates": []map[string]any{{
			"content": map[string]any{"parts": []map[string]any{{"text": text}}}, "finishReason": finish,
		}}})
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestGeminiAdvises(t *testing.T) {
	srv := geminiServer(t, http.StatusOK, "STOP", `{"direction":"short","confidence":81,"reasons":"down"}`)
	g, err := advisor.NewGemini("g-key", "gemini-test", srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	a, err := g.Advise(context.Background(), request())
	if err != nil || a.Direction != signal.Short || a.Confidence != 81 {
		t.Fatalf("Advise() = %+v, %v", a, err)
	}
}

func TestGeminiFailures(t *testing.T) {
	for name, srv := range map[string]*httptest.Server{
		"status": geminiServer(t, http.StatusInternalServerError, "STOP", ""),
		"safety": geminiServer(t, http.StatusOK, "SAFETY", `{"direction":"long","confidence":90,"reasons":""}`),
		"shape":  geminiServer(t, http.StatusOK, "STOP", `{"direction":"long"}`),
	} {
		g, _ := advisor.NewGemini("g-key", "gemini-test", srv.URL)
		if _, err := g.Advise(context.Background(), request()); err == nil {
			t.Errorf("%s: Advise() error = nil", name)
		}
	}
	if _, err := advisor.NewGemini("", "m", ""); err == nil {
		t.Error("no key accepted")
	}
	if _, err := advisor.NewGemini("k", "", ""); err == nil {
		t.Error("no model accepted")
	}
	if _, err := advisor.NewGemini("k", "../x", ""); err == nil {
		t.Error("a path in the model accepted")
	}
}
