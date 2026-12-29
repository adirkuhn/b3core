package advisor

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"

	"github.com/adirkuhn/b3core/tools/winbot/application"
	"github.com/adirkuhn/b3core/tools/winbot/domain/advice"
)

// DefaultClaudeModel is the model asked when the settings name none.
const DefaultClaudeModel = "claude-opus-5-6"

// Claude asks a Claude model through the Anthropic API.
type Claude struct {
	client anthropic.Client
	model  string
	effort anthropic.BetaOutputConfigEffort
}

// NewClaude builds an advisor with an API key. Extra options, such as a base
// URL, are for tests.
func NewClaude(key, model, effort string, opts ...option.RequestOption) (*Claude, error) {
	if key == "" {
		return nil, errors.New("no Anthropic API key")
	}
	if model == "" {
		model = DefaultClaudeModel
	}
	if effort == "" {
		effort = "medium"
	}
	switch effort {
	case "low", "medium", "high", "xhigh", "max":
	default:
		return nil, fmt.Errorf("unknown effort %q: use low, medium, high, xhigh or max", effort)
	}
	// The SDK retries on its own; the engine bounds the wait with its timeout.
	opts = append([]option.RequestOption{option.WithAPIKey(key), option.WithMaxRetries(1)}, opts...)
	return &Claude{client: anthropic.NewClient(opts...), model: model, effort: anthropic.BetaOutputConfigEffort(effort)}, nil
}

// Name names the model.
func (c *Claude) Name() string { return c.model }

// Advise asks the model to judge the trade.
func (c *Claude) Advise(ctx context.Context, req application.AdviceRequest) (advice.Advice, error) {
	msg, err := c.client.Beta.Messages.New(ctx, anthropic.BetaMessageNewParams{
		Model:     c.model,
		MaxTokens: 4096,
		System:    []anthropic.BetaTextBlockParam{{Text: System}},
		Messages:  []anthropic.BetaMessageParam{anthropic.NewBetaUserMessage(anthropic.NewBetaTextBlock(Prompt(req)))},
		OutputConfig: anthropic.BetaOutputConfigParam{
			Effort: c.effort,
			Format: anthropic.BetaJSONOutputFormatParam{Schema: Schema},
		},
		// A refused request is served again by a fallback model.
		Betas:     []anthropic.AnthropicBeta{anthropic.AnthropicBetaServerSideFallback2026_07_01},
		Fallbacks: anthropic.BetaFallbacksParamOfDefault(),
	})
	if err != nil {
		return advice.Advice{}, fmt.Errorf("claude: %w", err)
	}
	switch msg.StopReason {
	case anthropic.BetaStopReasonRefusal:
		return advice.Advice{}, errors.New("claude refused to answer")
	case anthropic.BetaStopReasonSchemaEnforcementFailed:
		return advice.Advice{}, errors.New("claude did not answer in the expected shape")
	case anthropic.BetaStopReasonMaxTokens:
		return advice.Advice{}, errors.New("claude ran out of tokens")
	}
	var text strings.Builder
	for _, block := range msg.Content {
		if t, ok := block.AsAny().(anthropic.BetaTextBlock); ok {
			text.WriteString(t.Text)
		}
	}
	return Parse(text.String())
}
