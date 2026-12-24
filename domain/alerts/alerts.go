// Package alerts tells users about the signals they asked for.
package alerts

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/urn"
)

var (
	// ErrInvalidRule means that the rule asks for nothing or names a bad ticker.
	ErrInvalidRule = errors.New("alerts: invalid rule")
	// ErrNoRule means that the user has no rule.
	ErrNoRule = errors.New("alerts: no rule")
	// ErrNotFound means that no such notification exists for the user.
	ErrNotFound = errors.New("alerts: notification not found")
	// ErrNotLinked means that the user has no Telegram chat.
	ErrNotLinked = errors.New("alerts: no Telegram chat")
	// ErrTelegramUnavailable means that no bot is configured.
	ErrTelegramUnavailable = errors.New("alerts: Telegram is not configured")
	// ErrBlocked means that the user blocked the bot or left the chat.
	ErrBlocked = errors.New("alerts: the chat does not take messages")
)

// MaxTickers is how many tickers a rule may name.
const MaxTickers = 50

// CodeLifetime is how long a code links a chat.
const CodeLifetime = 15 * time.Minute

var (
	shareTicker = regexp.MustCompile(`^[A-Z][A-Z0-9]{3}[0-9]{1,2}$`)
	botUsername = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{4,31}$`)
	startCode   = regexp.MustCompile(`^/start ([A-Za-z0-9_-]{1,64})$`)
)

// RuleInput is what a user chooses.
type RuleInput struct {
	Bullish   bool
	Bearish   bool
	Tickers   []string
	OnConfirm bool
	Telegram  bool
}

// Rule says which signals a user hears about. No tickers means every share
// that the scan reads.
type Rule struct {
	UserID uuid.UUID
	RuleInput
	UpdatedAt time.Time
}

// NewRule checks a choice and sorts its tickers.
func NewRule(user uuid.UUID, in RuleInput) (Rule, error) {
	if !in.Bullish && !in.Bearish {
		return Rule{}, fmt.Errorf("%w: choose a direction", ErrInvalidRule)
	}
	tickers := slices.Clone(in.Tickers)
	slices.Sort(tickers)
	tickers = slices.Compact(tickers)
	if len(tickers) > MaxTickers {
		return Rule{}, fmt.Errorf("%w: at most %d tickers", ErrInvalidRule, MaxTickers)
	}
	for _, t := range tickers {
		if !shareTicker.MatchString(t) {
			return Rule{}, fmt.Errorf("%w: ticker %q", ErrInvalidRule, t)
		}
	}
	in.Tickers = tickers
	return Rule{UserID: user, RuleInput: in}, nil
}

// Matches tells whether the rule asks for a signal.
func (r Rule) Matches(ticker string, direction chart.Direction, kind chart.SignalKind) bool {
	if direction == chart.Bullish && !r.Bullish || direction == chart.Bearish && !r.Bearish ||
		direction != chart.Bullish && direction != chart.Bearish {
		return false
	}
	if kind == chart.SignalConfirmed && !r.OnConfirm {
		return false
	}
	return len(r.Tickers) == 0 || slices.Contains(r.Tickers, ticker)
}

// Notification tells a user about a signal.
type Notification struct {
	ID          uuid.UUID
	UserID      uuid.UUID
	Kind        chart.SignalKind
	Ticker      string
	Setup       chart.SetupName
	Direction   chart.Direction
	Date        time.Time
	Level       float64
	ConfirmedOn *time.Time
	CreatedAt   time.Time
	ReadAt      *time.Time
}

// URI returns the canonical URI of the notification.
func (n Notification) URI() string { return urn.New("notification", n.ID) }

var setupNames = map[chart.SetupName]string{
	chart.RSIEarlyBreakout: "rompimento antecipado do IFR",
	chart.RSIDivergence:    "divergência do IFR",
	chart.BollingerReentry: "retorno às bandas de Bollinger",
}

func brazilian(d time.Time) string { return d.Format("02/01/2006") }

func price(v float64) string { return strings.Replace(strconv.FormatFloat(v, 'f', 2, 64), ".", ",", 1) }

// Message is the text sent to Telegram, in Portuguese like the users. site is
// the public origin of the platform, or empty.
func (n Notification) Message(site string) string {
	side, beyond := "alta", "acima de"
	if n.Direction == chart.Bearish {
		side, beyond = "baixa", "abaixo de"
	}
	name := setupNames[n.Setup]
	if name == "" {
		name = string(n.Setup)
	}
	var b strings.Builder
	if n.Kind == chart.SignalConfirmed && n.ConfirmedOn != nil {
		fmt.Fprintf(&b, "%s confirmou o %s de %s de %s: fechou %s %s em %s.", n.Ticker, name, side, brazilian(n.Date), beyond,
			price(n.Level), brazilian(*n.ConfirmedOn))
	} else {
		fmt.Fprintf(&b, "%s: %s de %s em %s. Confirma com um fechamento %s %s nos próximos 10 pregões.", n.Ticker, name, side,
			brazilian(n.Date), beyond, price(n.Level))
	}
	if site != "" {
		fmt.Fprintf(&b, "\n%s/assets/%s", strings.TrimRight(site, "/"), url.PathEscape(n.Ticker))
	}
	b.WriteString("\nNão é recomendação de investimento.")
	return b.String()
}

// NewCode returns a random code to link a chat and its hash, which is all
// that is stored.
func NewCode() (code string, hash []byte, err error) {
	raw := make([]byte, 18)
	if _, err := rand.Read(raw); err != nil {
		return "", nil, err
	}
	code = base64.RawURLEncoding.EncodeToString(raw)
	return code, HashCode(code), nil
}

// HashCode returns the SHA-256 of a code.
func HashCode(code string) []byte {
	sum := sha256.Sum256([]byte(code))
	return sum[:]
}

// BotLink returns the link that opens the bot with the code, or false when
// the username cannot be a bot.
func BotLink(username, code string) (string, bool) {
	if !botUsername.MatchString(username) {
		return "", false
	}
	return "https://t.me/" + username + "?start=" + url.QueryEscape(code), true
}

// StartCode returns the code of a /start message, or empty.
func StartCode(text string) string {
	if m := startCode.FindStringSubmatch(text); m != nil {
		return m[1]
	}
	return ""
}

// Tenancy is the tenant and user of a code.
type Tenancy struct {
	TenantID uuid.UUID
	UserID   uuid.UUID
}

// Repository stores rules and notifications. Every method works in the
// tenant of the transaction, except Tenants, which looks across them.
type Repository interface {
	Rule(ctx context.Context, user uuid.UUID) (Rule, error)
	SaveRule(ctx context.Context, tenant uuid.UUID, r Rule) error
	RemoveRule(ctx context.Context, user uuid.UUID) (bool, error)
	// Rules returns the rules of the tenant of the transaction.
	Rules(ctx context.Context) ([]Rule, error)
	// Tenants returns the tenants with a rule that matches the signal.
	Tenants(ctx context.Context, ticker string, direction chart.Direction, kind chart.SignalKind) ([]uuid.UUID, error)
	// AddNotification returns false when the user already has it.
	AddNotification(ctx context.Context, tenant uuid.UUID, n Notification) (bool, error)
	// Notifications returns the latest notifications of a user and how many are unread.
	Notifications(ctx context.Context, user uuid.UUID, limit int) ([]Notification, int, error)
	Notification(ctx context.Context, id uuid.UUID) (Notification, error)
	// MarkRead marks every unread notification of the user and returns how many.
	MarkRead(ctx context.Context, user uuid.UUID, at time.Time) (int, error)
}

// Chats stores the Telegram chats of users and the codes that link them.
type Chats interface {
	// Chat returns the chat of a user, or ErrNotLinked.
	Chat(ctx context.Context, user uuid.UUID) (int64, error)
	SaveCode(ctx context.Context, owner Tenancy, hash []byte, expires time.Time) error
	// CodeOwner returns who asked for a code that has not expired, looking
	// across tenants.
	CodeOwner(ctx context.Context, hash []byte) (Tenancy, bool, error)
	// Link stores the chat of the owner and removes the owner's codes.
	Link(ctx context.Context, owner Tenancy, chat int64) error
	Unlink(ctx context.Context, user uuid.UUID) (bool, error)
}

// Messenger sends a message to a chat. It returns ErrTelegramUnavailable
// without a bot and ErrBlocked when the chat takes no messages.
type Messenger interface {
	Send(ctx context.Context, chat int64, text string) error
}
