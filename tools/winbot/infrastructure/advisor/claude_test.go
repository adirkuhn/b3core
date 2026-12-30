package advisor_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/anthropics/anthropic-sdk-go/v2/option"

	"github.com/adirkuhn/b3core/tools/winbot/domain/signal"
	"github.com/adirkuhn/b3core/tools/winbot/infrastructure/advisor"
)

func claudeServer(t *testing.T, stop, text string, seen *map[string]any) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer sk-test" {
			http.Error(w, `{"type":"error","error":{"type":"authentication_error","message":"bad key"}}`, http.StatusUnauthorized)
			return
		}
		body, _ := io.ReadAll(r.Body)
		if seen != nil {
			_ = json.Unmarshal(body, seen)
		}
		w.Header().Set("Content-Type", "application/json")
		resp := map[string]any{
			"id": "msg_1", "type": "message", "role": "assistant", "model": "claude-opus-5-6",
			"content":     []map[string]any{{"type": "text", "text": text}},
			"stop_reason": stop, "usage": map[string]any{"input_tokens": 10, "output_tokens": 10},
		}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestClaudeAdvises(t *testing.T) {
	var seen map[string]any
	srv := claudeServer(t, "end_turn", `{"direction":"long","confidence":88,"reasons":"all frames up"}`, &seen)
	c, err := advisor.NewClaude("sk-test", "", "", option.WithBaseURL(srv.URL))
	if err != nil {
		t.Fatal(err)
	}
	a, err := c.Advise(context.Background(), request())
	if err != nil {
		t.Fatalf("Advise() error = %v", err)
	}
	if a.Direction != signal.Long || a.Confidence != 88 {
		t.Errorf("Advise() = %+v", a)
	}
	if seen["model"] != advisor.DefaultClaudeModel || seen["fallbacks"] != "default" {
		t.Errorf("request model %v fallbacks %v", seen["model"], seen["fallbacks"])
	}
	cfg, _ := seen["output_config"].(map[string]any)
	if format, _ := cfg["format"].(map[string]any); format["type"] != "json_schema" || cfg["effort"] != "medium" {
		t.Errorf("output_config = %v", cfg)
	}
	msgs, _ := json.Marshal(seen["messages"])
	if !strings.Contains(string(msgs), "WING27") {
		t.Errorf("messages = %s", msgs)
	}
}

func TestClaudeRefusalIsAnError(t *testing.T) {
	srv := claudeServer(t, "refusal", "", nil)
	c, _ := advisor.NewClaude("sk-test", "", "", option.WithBaseURL(srv.URL))
	if _, err := c.Advise(context.Background(), request()); err == nil {
		t.Error("Advise() error = nil on a refusal")
	}
}

func TestClaudeBadAnswerIsAnError(t *testing.T) {
	srv := claudeServer(t, "end_turn", `{"direction":"long","confidence":"high"}`, nil)
	c, _ := advisor.NewClaude("sk-test", "", "", option.WithBaseURL(srv.URL))
	if _, err := c.Advise(context.Background(), request()); err == nil {
		t.Error("Advise() error = nil on a bad answer")
	}
}

func TestClaudeSettings(t *testing.T) {
	if _, err := advisor.NewClaude("", "", ""); err == nil {
		t.Error("no key accepted")
	}
	if _, err := advisor.NewClaude("k", "", "fast"); err == nil {
		t.Error("bad effort accepted")
	}
}
