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
	// The watchlist: the prices a user set, every setup and the new ideas of
	// the shares it holds.
	WatchLevels bool
	WatchSetups bool
	WatchIdeas  bool
}

// DefaultRule is what a user without a rule hears about: the watchlist, in
// the site only.
var DefaultRule = Rule{RuleInput: RuleInput{WatchLevels: true, WatchSetups: true, WatchIdeas: true}}

// Rule says which signals a user hears about. No tickers means every share
// that the scan reads.
type Rule struct {
	UserID uuid.UUID
	RuleInput
	UpdatedAt time.Time
}

// NewRule checks a choice and sorts its tickers.
func NewRule(user uuid.UUID, in RuleInput) (Rule, error) {
	if !in.Bullish && !in.Bearish && !in.WatchLevels && !in.WatchSetups && !in.WatchIdeas {
		return Rule{}, fmt.Errorf("%w: choose something to hear about", ErrInvalidRule)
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

// Matches tells whether the rule asks for a signal of the scan. The rule is
// about the early breakouts of the RSI.
func (r Rule) Matches(ticker string, setup chart.SetupName, direction chart.Direction, kind chart.SignalKind) bool {
	if setup != chart.RSIEarlyBreakout {
		return false
	}
	if direction == chart.Bullish && !r.Bullish || direction == chart.Bearish && !r.Bearish ||
		direction != chart.Bullish && direction != chart.Bearish {
		return false
	}
	if kind == chart.SignalConfirmed && !r.OnConfirm {
		return false
	}
	return len(r.Tickers) == 0 || slices.Contains(r.Tickers, ticker)
}

// Kind is what a notification tells.
type Kind string

// The kinds.
const (
	// Detected and Confirmed tell a signal of the scan.
	Detected  Kind = "detected"
	Confirmed Kind = "confirmed"
	// LevelReached tells that the price reached a level of the watchlist.
	LevelReached Kind = "level_reached"
	// IdeaNew tells an idea of a structure the session before did not have.
	IdeaNew Kind = "idea_new"
	// EntryReached tells that an idea costs no more than the entry a user set.
	EntryReached Kind = "entry_reached"
)

// KindOf is the kind of a signal.
func KindOf(k chart.SignalKind) Kind { return Kind(k) }

// Mark is a level of the watchlist.
type Mark string

// The marks.
const (
	// BuyBelow is reached when the low of a session is at or below it.
	BuyBelow Mark = "buy_below"
	// SellAbove is reached when the high of a session is at or above it.
	SellAbove Mark = "sell_above"
)

// Notification tells a user about a signal, a level or an idea. Date is the
// session it is about.
type Notification struct {
	ID     uuid.UUID
	UserID uuid.UUID
	Kind   Kind
	Ticker string
	Date   time.Time
	// Setup and Direction are set for signals.
	Setup       chart.SetupName
	Direction   chart.Direction
	ConfirmedOn *time.Time
	// Level is the level of a signal, the level of a mark or the entry a user set.
	Level *float64
	// Mark and Price, the low or the high that reached it, are set for levels.
	Mark  Mark
	Price *float64
	// Structure, Cost and Expiry are set for ideas. Cost is negative for a credit.
	Structure string
	Cost      *float64
	Expiry    *time.Time
	CreatedAt time.Time
	ReadAt    *time.Time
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

// cost reads a net price: a credit when money is received.
func cost(v float64) string {
	switch {
	case v < 0:
		return "crédito de " + price(-v)
	case v > 0:
		return "débito de " + price(v)
	}
	return "custo zero"
}

func valueOf(v *float64) float64 {
	if v == nil {
		return 0
	}
	return *v
}

// Message is the text sent to Telegram, in Portuguese like the users. site is
// the public origin of the platform, or empty.
func (n Notification) Message(site string) string {
	var b strings.Builder
	switch n.Kind {
	case LevelReached:
		low, side := "mínima", "compra"
		if n.Mark == SellAbove {
			low, side = "máxima", "venda"
		}
		fmt.Fprintf(&b, "%s fez %s de %s em %s e chegou ao seu preço de %s, %s.", n.Ticker, low, price(valueOf(n.Price)),
			brazilian(n.Date), side, price(valueOf(n.Level)))
	case IdeaNew, EntryReached:
		structure := strings.ReplaceAll(n.Structure, "_", " ")
		expiry := ""
		if n.Expiry != nil {
			expiry = " de vencimento " + brazilian(*n.Expiry)
		}
		if n.Kind == IdeaNew {
			fmt.Fprintf(&b, "%s: nova ideia de %s%s depois do pregão de %s, com %s.", n.Ticker, structure, expiry, brazilian(n.Date),
				cost(valueOf(n.Cost)))
		} else {
			fmt.Fprintf(&b, "%s: a %s%s chegou à sua entrada depois do pregão de %s: %s, para uma entrada de %s.", n.Ticker, structure,
				expiry, brazilian(n.Date), cost(valueOf(n.Cost)), cost(valueOf(n.Level)))
		}
	default:
		n.signalMessage(&b)
	}
	if site != "" {
		fmt.Fprintf(&b, "\n%s/assets/%s", strings.TrimRight(site, "/"), url.PathEscape(n.Ticker))
	}
	b.WriteString("\nNão é recomendação de investimento.")
	return b.String()
}

func (n Notification) signalMessage(b *strings.Builder) {
	side, beyond := "alta", "acima de"
	if n.Direction == chart.Bearish {
		side, beyond = "baixa", "abaixo de"
	}
	name := setupNames[n.Setup]
	if name == "" {
		name = string(n.Setup)
	}
	switch {
	case n.Kind == Confirmed && n.ConfirmedOn != nil:
		fmt.Fprintf(b, "%s confirmou o %s de %s de %s: fechou %s %s em %s.", n.Ticker, name, side, brazilian(n.Date), beyond,
			price(valueOf(n.Level)), brazilian(*n.ConfirmedOn))
	case n.Level == nil:
		fmt.Fprintf(b, "%s: %s de %s em %s.", n.Ticker, name, side, brazilian(n.Date))
	default:
		fmt.Fprintf(b, "%s: %s de %s em %s. Confirma com um fechamento %s %s nos próximos 10 pregões.", n.Ticker, name, side,
			brazilian(n.Date), beyond, price(*n.Level))
	}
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
