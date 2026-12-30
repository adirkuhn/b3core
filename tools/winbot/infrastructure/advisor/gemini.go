package advisor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/adirkuhn/b3core/tools/winbot/application"
	"github.com/adirkuhn/b3core/tools/winbot/domain/advice"
)

// GeminiURL is the Gemini API of Google.
const GeminiURL = "https://generativelanguage.googleapis.com"

// Gemini asks a Gemini model through the API of Google.
type Gemini struct {
	key, model, base string
	http             *http.Client
}

// NewGemini builds an advisor with an API key. The model must be named in
// the settings, such as the one Google lists as current.
func NewGemini(key, model, base string) (*Gemini, error) {
	if key == "" {
		return nil, errors.New("no Gemini API key")
	}
	if model == "" || strings.ContainsAny(model, "/?#") {
		return nil, fmt.Errorf("gemini model %q: name one, such as gemini-2.5-pro", model)
	}
	if base == "" {
		base = GeminiURL
	}
	return &Gemini{key: key, model: model, base: strings.TrimRight(base, "/"), http: &http.Client{Timeout: time.Minute}}, nil
}

// Name names the model.
func (g *Gemini) Name() string { return g.model }

type geminiPart struct {
	Text string `json:"text"`
}

type geminiContent struct {
	Role  string       `json:"role,omitempty"`
	Parts []geminiPart `json:"parts"`
}

// geminiSchema is Schema in the OpenAPI subset of Gemini, which has no
// additionalProperties.
var geminiSchema = map[string]any{
	"type": "OBJECT",
	"properties": map[string]any{
		"direction":  map[string]any{"type": "STRING", "enum": []string{"long", "short", "none"}},
		"confidence": map[string]any{"type": "INTEGER"},
		"reasons":    map[string]any{"type": "STRING"},
	},
	"required": []string{"direction", "confidence", "reasons"},
}

// maxBody bounds the answer read.
const maxBody = 1 << 20

// Advise asks the model to judge the trade.
func (g *Gemini) Advise(ctx context.Context, req application.AdviceRequest) (advice.Advice, error) {
	body, err := json.Marshal(map[string]any{
		"systemInstruction": geminiContent{Parts: []geminiPart{{Text: System}}},
		"contents":          []geminiContent{{Role: "user", Parts: []geminiPart{{Text: Prompt(req)}}}},
		"generationConfig":  map[string]any{"responseMimeType": "application/json", "responseSchema": geminiSchema},
	})
	if err != nil {
		return advice.Advice{}, err
	}
	endpoint := fmt.Sprintf("%s/v1beta/models/%s:generateContent", g.base, url.PathEscape(g.model))
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return advice.Advice{}, err
	}
	r.Header.Set("Content-Type", "application/json")
	// The key goes in a header, never in the URL, so that it stays out of logs.
	r.Header.Set("x-goog-api-key", g.key)
	resp, err := g.http.Do(r)
	if err != nil {
		return advice.Advice{}, fmt.Errorf("gemini: %w", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return advice.Advice{}, fmt.Errorf("gemini: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return advice.Advice{}, fmt.Errorf("gemini: status %d: %s", resp.StatusCode, Clean(string(raw), 200))
	}
	var out struct {
		Candidates []struct {
			Content      geminiContent `json:"content"`
			FinishReason string        `json:"finishReason"`
		} `json:"candidates"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return advice.Advice{}, fmt.Errorf("gemini: %w", err)
	}
	if len(out.Candidates) == 0 {
		return advice.Advice{}, errors.New("gemini gave no answer")
	}
	c := out.Candidates[0]
	if c.FinishReason != "" && c.FinishReason != "STOP" {
		return advice.Advice{}, fmt.Errorf("gemini stopped: %s", Clean(c.FinishReason, 40))
	}
	var text strings.Builder
	for _, p := range c.Content.Parts {
		text.WriteString(p.Text)
	}
	return Parse(text.String())
}
