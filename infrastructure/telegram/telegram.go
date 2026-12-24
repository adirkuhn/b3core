// Package telegram talks to the Bot API of Telegram: it sends the alerts and
// reads the messages that link chats.
package telegram

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/adirkuhn/b3core/domain/alerts"
)

// Host is the origin of the Bot API.
const Host = "https://api.telegram.org"

const (
	// pollSeconds is how long Telegram holds a request for updates open.
	pollSeconds = 25
	maxBody     = 1 << 20
)

// TokenSource returns the token of the bot, or empty when none is set. It is
// read for each request, so that a new token takes effect at once.
type TokenSource func(ctx context.Context) (string, error)

// Client calls the Bot API.
type Client struct {
	host  string
	token TokenSource
	http  *http.Client
}

// NewClient returns a client for the given origin.
func NewClient(host string, token TokenSource) *Client {
	return &Client{host: host, token: token, http: &http.Client{Timeout: (pollSeconds + 10) * time.Second}}
}

var _ alerts.Messenger = (*Client)(nil)

type answer struct {
	OK          bool            `json:"ok"`
	ErrorCode   int             `json:"error_code"`
	Description string          `json:"description"`
	Result      json.RawMessage `json:"result"`
}

// tokenForm is the form of the tokens BotFather gives.
var tokenForm = regexp.MustCompile(`^[0-9]{1,20}:[A-Za-z0-9_-]{1,128}$`)

// errRequest is a failed request without its address, which holds the token.
var errRequest = errors.New("telegram: request failed")

func (c *Client) call(ctx context.Context, method string, query url.Values, body any) (json.RawMessage, error) {
	token, err := c.token(ctx)
	if err != nil {
		return nil, fmt.Errorf("read the bot token: %w", err)
	}
	// The token goes in the path: one of another form could change the request.
	if !tokenForm.MatchString(token) {
		return nil, alerts.ErrTelegramUnavailable
	}
	address := c.host + "/bot" + token + "/" + method
	if query != nil {
		address += "?" + query.Encode()
	}
	var payload io.Reader
	verb := http.MethodGet
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		payload, verb = bytes.NewReader(encoded), http.MethodPost
	}
	req, err := http.NewRequestWithContext(ctx, verb, address, payload)
	if err != nil {
		return nil, fmt.Errorf("%w: %s", errRequest, method)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		var urlErr *url.Error
		if errors.As(err, &urlErr) {
			err = urlErr.Err // the address holds the token
		}
		return nil, fmt.Errorf("%w: %s: %w", errRequest, method, err)
	}
	defer func() { _ = resp.Body.Close() }()
	var a answer
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxBody)).Decode(&a); err != nil {
		return nil, fmt.Errorf("%w: %s: status %d", errRequest, method, resp.StatusCode)
	}
	if !a.OK {
		// A blocked bot or a deleted chat. Other bad requests are faults of
		// the message, which must not end the link.
		if a.ErrorCode == http.StatusForbidden || a.ErrorCode == http.StatusBadRequest && strings.Contains(a.Description, "chat not found") {
			return nil, fmt.Errorf("%w: %d", alerts.ErrBlocked, a.ErrorCode)
		}
		return nil, fmt.Errorf("%w: %s: status %d", errRequest, method, a.ErrorCode)
	}
	return a.Result, nil
}

// Send implements alerts.Messenger.
func (c *Client) Send(ctx context.Context, chat int64, text string) error {
	_, err := c.call(ctx, "sendMessage", nil, map[string]any{"chat_id": chat, "text": text, "link_preview_options": map[string]bool{"is_disabled": true}})
	return err
}

// Update is a message to the bot.
type Update struct {
	ID      int64 `json:"update_id"`
	Message *struct {
		Chat struct {
			ID   int64  `json:"id"`
			Type string `json:"type"`
		} `json:"chat"`
		Text string `json:"text"`
	} `json:"message"`
}

// Updates waits for the messages after the offset.
func (c *Client) Updates(ctx context.Context, offset int64) ([]Update, error) {
	query := url.Values{"offset": {strconv.FormatInt(offset, 10)}, "timeout": {strconv.Itoa(pollSeconds)},
		"allowed_updates": {`["message"]`}}
	raw, err := c.call(ctx, "getUpdates", query, nil)
	if err != nil {
		return nil, err
	}
	var updates []Update
	if err := json.Unmarshal(raw, &updates); err != nil {
		return nil, fmt.Errorf("%w: getUpdates: %w", errRequest, err)
	}
	return updates, nil
}

// Linker links the chat that sent a /start message with a valid code.
type Linker interface {
	Execute(ctx context.Context, text string, chat int64) (bool, error)
}

// The answers of the bot.
const (
	answerLinked  = "Pronto: este chat recebe os alertas do b3core. Para parar, desconecte na página de alertas."
	answerStale   = "Este código expirou ou já foi usado. Gere outro na página de alertas do b3core."
	answerPrivate = "Os alertas vão só para uma conversa privada com o bot."
	answerHelp    = "Para receber alertas, abra o link da página de alertas do b3core."
)

// Poller reads the messages to the bot and links chats.
type Poller struct {
	client *Client
	linker Linker
	log    *slog.Logger
	// Wait is the pause without a token or after a failure.
	Wait time.Duration
}

// NewPoller returns a poller.
func NewPoller(client *Client, linker Linker, log *slog.Logger) *Poller {
	return &Poller{client: client, linker: linker, log: log, Wait: time.Minute}
}

// Run reads messages until the context ends. Telegram keeps the messages
// that were not confirmed by a later offset, so a restart misses none.
func (p *Poller) Run(ctx context.Context) {
	var offset int64
	for ctx.Err() == nil {
		updates, err := p.client.Updates(ctx, offset)
		if err != nil {
			if !errors.Is(err, alerts.ErrTelegramUnavailable) && ctx.Err() == nil {
				p.log.WarnContext(ctx, "could not read the messages to the bot", "error", err)
			}
			select {
			case <-ctx.Done():
			case <-time.After(p.Wait):
			}
			continue
		}
		for _, u := range updates {
			offset = max(offset, u.ID+1)
			if u.Message != nil {
				p.answer(ctx, u.Message.Chat.ID, u.Message.Chat.Type, u.Message.Text)
			}
		}
	}
}

func (p *Poller) answer(ctx context.Context, chat int64, kind, text string) {
	reply := answerHelp
	switch {
	case kind != "private":
		reply = answerPrivate
	case alerts.StartCode(text) != "":
		linked, err := p.linker.Execute(ctx, text, chat)
		if err != nil {
			p.log.ErrorContext(ctx, "could not link a chat", "error", err)
			return
		}
		reply = answerStale
		if linked {
			reply = answerLinked
		}
	}
	if err := p.client.Send(ctx, chat, reply); err != nil && ctx.Err() == nil {
		p.log.WarnContext(ctx, "could not answer a message to the bot", "error", err)
	}
}
