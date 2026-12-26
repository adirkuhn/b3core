package telegram_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/adirkuhn/b3core/domain/alerts"
	"github.com/adirkuhn/b3core/infrastructure/telegram"
)

const token = "123:secret-token"

type bot struct {
	mu      sync.Mutex
	sent    []map[string]any
	updates []string
	offsets []string
	status  int
	reply   string
}

func (b *bot) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	b.mu.Lock()
	defer b.mu.Unlock()
	switch r.URL.Path {
	case "/bot" + token + "/sendMessage":
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		b.sent = append(b.sent, body)
		if b.status != 0 {
			w.WriteHeader(b.status)
			_, _ = io.WriteString(w, b.reply)
			return
		}
		_, _ = io.WriteString(w, `{"ok":true,"result":{}}`)
	case "/bot" + token + "/getUpdates":
		b.offsets = append(b.offsets, r.URL.Query().Get("offset"))
		result := "[" + strings.Join(b.updates, ",") + "]"
		b.updates = nil
		_, _ = io.WriteString(w, `{"ok":true,"result":`+result+`}`)
	default:
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, `{"ok":false,"error_code":404,"description":"Not Found"}`)
	}
}

func fixed(t string) telegram.TokenSource {
	return func(context.Context) (string, error) { return t, nil }
}

func TestSendMessage(t *testing.T) {
	b := &bot{}
	server := httptest.NewServer(b)
	defer server.Close()
	client := telegram.NewClient(server.URL, fixed(token))
	if err := client.Send(t.Context(), 42, "PETR4: rompimento"); err != nil {
		t.Fatal(err)
	}
	if len(b.sent) != 1 || b.sent[0]["chat_id"] != float64(42) || b.sent[0]["text"] != "PETR4: rompimento" {
		t.Errorf("sent = %v", b.sent)
	}
	for status, want := range map[int]error{http.StatusForbidden: alerts.ErrBlocked, http.StatusBadRequest: alerts.ErrBlocked} {
		b.status, b.reply = status, `{"ok":false,"error_code":403,"description":"Forbidden: bot was blocked by the user"}`
		if status == http.StatusBadRequest {
			b.reply = `{"ok":false,"error_code":400,"description":"Bad Request: chat not found"}`
		}
		if err := client.Send(t.Context(), 42, "x"); !errors.Is(err, want) {
			t.Errorf("%d: error = %v", status, err)
		}
	}
	b.status, b.reply = http.StatusBadRequest, `{"ok":false,"error_code":400,"description":"Bad Request: message is too long"}`
	if err := client.Send(t.Context(), 42, "x"); err == nil || errors.Is(err, alerts.ErrBlocked) {
		t.Errorf("a bad message: %v", err)
	}
	b.status, b.reply = http.StatusTooManyRequests, `{"ok":false,"error_code":429,"description":"Too Many Requests"}`
	err := client.Send(t.Context(), 42, "x")
	if err == nil || errors.Is(err, alerts.ErrBlocked) || strings.Contains(err.Error(), token) {
		t.Errorf("429: error = %v", err)
	}
	if err := telegram.NewClient(server.URL, fixed("")).Send(t.Context(), 42, "x"); !errors.Is(err, alerts.ErrTelegramUnavailable) {
		t.Errorf("no token: %v", err)
	}
}

// The token is part of the path, so no error may show the address.
func TestErrorsHideTheToken(t *testing.T) {
	client := telegram.NewClient("http://127.0.0.1:1", fixed(token))
	err := client.Send(t.Context(), 42, "x")
	if err == nil || strings.Contains(err.Error(), token) || strings.Contains(err.Error(), "secret") {
		t.Errorf("error = %v", err)
	}
}

// A token is pasted by an admin: one that is not of the form of BotFather
// cannot change the method or the query of the request.
func TestATokenOfAnotherFormIsNotSent(t *testing.T) {
	asked := false
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { asked = true }))
	defer server.Close()
	for _, bad := range []string{"123:abc/getMe?x=", "123:abc#", "abc", "123:a b", "../123:abc"} {
		err := telegram.NewClient(server.URL, fixed(bad)).Send(t.Context(), 42, "x")
		if !errors.Is(err, alerts.ErrTelegramUnavailable) {
			t.Errorf("%q: error = %v", bad, err)
		}
	}
	if asked {
		t.Error("a request was sent")
	}
}

type linker struct {
	mu    sync.Mutex
	texts []string
	chats []int64
}

func (l *linker) Execute(_ context.Context, text string, chat int64) (bool, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.texts, l.chats = append(l.texts, text), append(l.chats, chat)
	return text == "/start good", nil
}

func TestThePollerLinksChatsAndAnswers(t *testing.T) {
	b := &bot{updates: []string{
		`{"update_id":10,"message":{"chat":{"id":7,"type":"private"},"text":"/start good"}}`,
		`{"update_id":11,"message":{"chat":{"id":8,"type":"private"},"text":"/start stale"}}`,
		`{"update_id":12,"message":{"chat":{"id":9,"type":"group"},"text":"/start good"}}`,
		`{"update_id":13,"message":{"chat":{"id":7,"type":"private"},"text":"oi"}}`,
	}}
	server := httptest.NewServer(b)
	defer server.Close()
	l := &linker{}
	poller := telegram.NewPoller(telegram.NewClient(server.URL, fixed(token)), l, slog.New(slog.DiscardHandler))
	poller.Wait = 10 * time.Millisecond
	ctx, cancel := context.WithTimeout(t.Context(), 500*time.Millisecond)
	defer cancel()
	done := make(chan struct{})
	go func() { poller.Run(ctx); close(done) }()
	deadline := time.After(2 * time.Second)
	// Wait for the four answers and the next poll, which confirms them.
	for {
		b.mu.Lock()
		n, polls := len(b.sent), len(b.offsets)
		b.mu.Unlock()
		if n >= 4 && polls >= 2 {
			break
		}
		select {
		case <-deadline:
			t.Fatalf("sent = %v", b.sent)
		case <-time.After(10 * time.Millisecond):
		}
	}
	cancel()
	<-done
	l.mu.Lock()
	defer l.mu.Unlock()
	// A group is no place for the alerts of one user.
	if len(l.texts) != 2 || l.chats[0] != 7 || l.chats[1] != 8 {
		t.Errorf("linked %v %v", l.texts, l.chats)
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if !strings.Contains(b.sent[0]["text"].(string), "Pronto") || !strings.Contains(b.sent[1]["text"].(string), "expirou") ||
		b.sent[2]["chat_id"] != float64(9) || !strings.Contains(b.sent[3]["text"].(string), "página de alertas") {
		t.Errorf("answers = %v", b.sent)
	}
	if len(b.offsets) < 2 || b.offsets[0] != "0" || b.offsets[1] != "14" {
		t.Errorf("offsets = %v", b.offsets)
	}
}

func TestThePollerWaitsForAToken(t *testing.T) {
	poller := telegram.NewPoller(telegram.NewClient("http://127.0.0.1:1", fixed("")), &linker{}, slog.New(slog.DiscardHandler))
	poller.Wait = time.Millisecond
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Millisecond)
	defer cancel()
	poller.Run(ctx) // returns when the context ends
}
