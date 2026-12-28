package strategy

import (
	"context"
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/domain/chart"
	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/pricing"
)

var (
	// ErrInvalidCustom means a strategy an admin built breaks a rule of its
	// template; InvalidCustomError names the field.
	ErrInvalidCustom = errors.New("strategy: invalid custom strategy")
	// ErrCustomNotFound means no strategy an admin built has that id.
	ErrCustomNotFound = errors.New("strategy: custom strategy not found")
	// ErrTooManyCustom means MaxCustomStrategies is reached.
	ErrTooManyCustom = errors.New("strategy: too many custom strategies")
	// ErrBuiltIn means a strategy of the engine was taken for one an admin
	// built: it is tuned, not rewritten.
	ErrBuiltIn = errors.New("strategy: a strategy of the engine is not built by hand")
)

// InvalidCustomError tells which field of a custom strategy is wrong.
type InvalidCustomError struct{ Field string }

func (e *InvalidCustomError) Error() string { return fmt.Sprintf("%v: %s", ErrInvalidCustom, e.Field) }

func (e *InvalidCustomError) Unwrap() error { return ErrInvalidCustom }

// Limits of the strategies an admin builds.
const (
	MaxCustomStrategies = 50
	MaxCustomLegs       = 4
	MaxRatio            = 10
	MaxNameLength       = 60
	MinNameLength       = 3
	MaxDescription      = 500
)

// StrikeRule tells how the strike of a leg is chosen.
type StrikeRule string

// The rules of the strikes.
const (
	// ByDelta takes the option whose delta is nearest the value, 0.01 to 0.99.
	ByDelta StrikeRule = "delta"
	// ByDistance takes the strike nearest the spot moved by the value, a
	// share from -0.5 to 0.5.
	ByDistance StrikeRule = "distance"
	// AtTheMoney takes the strike nearest the spot.
	AtTheMoney StrikeRule = "atm"
	// FromLeg takes the strike nearest that of an earlier leg moved by the
	// value, a share from -0.5 to 0.5.
	FromLeg StrikeRule = "from_leg"
)

// LegTemplate is a leg of a strategy an admin built.
type LegTemplate struct {
	Side       Side
	Instrument Instrument
	// Ratio is the quantity of the leg against the others, 1 to 10.
	Ratio int
	// Strike, Value and From choose the strike of an option; From counts the
	// legs from zero.
	Strike StrikeRule
	Value  float64
	From   int
	// Later takes the option of the later expiry of the template.
	Later bool
}

// Window is a span of expiries, in sessions from the session of the idea.
type Window struct{ Nearest, Typical, Farthest int }

// Template is what an admin builds: the legs, when the engine suggests them
// and how they are managed.
type Template struct {
	Legs []LegTemplate
	// Regimes and Brackets are where it is suggested; empty for any. Brackets
	// never include an unknown volatility.
	Regimes  []chart.Regime
	Brackets []Bracket
	// Direction, when set, asks for a setup of the chart in that direction.
	Direction chart.Direction
	// BeforeResults suggests it only with the results of the company within a
	// week, on an expiry after them.
	BeforeResults bool
	Expiry        Window
	// LaterExpiry is beyond the expiry of the template, for legs taken later.
	LaterExpiry Window
	// TakeProfit and StopLoss are shares of the most it earns and loses; zero
	// for none. ExitSessions is how long before the expiry it is unwound.
	TakeProfit   float64
	StopLoss     float64
	ExitSessions int
}

// CustomStrategy is a strategy an admin built. Its key names it like the
// structures of the engine.
type CustomStrategy struct {
	ID          uuid.UUID
	Key         Structure
	Name        string
	Description string
	Enabled     bool
	Template    Template
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// CustomStrategies stores the strategies admins built, one list for the
// platform.
type CustomStrategies interface {
	List(ctx context.Context) ([]CustomStrategy, error)
	// Get returns ErrCustomNotFound for a key no strategy has.
	Get(ctx context.Context, key Structure) (CustomStrategy, error)
	Save(ctx context.Context, c CustomStrategy) error
	// Delete reports whether it existed.
	Delete(ctx context.Context, key Structure) (bool, error)
}

// customKey is the shape of the key of a custom strategy: letters and
// underscores, as the watchlist takes them.
var customKey = regexp.MustCompile(`^custom_[a-z]{8}$`)

// NewCustomKey returns a key for a new custom strategy from eight random
// letters.
func NewCustomKey(id uuid.UUID) Structure {
	var b strings.Builder
	b.WriteString("custom_")
	for _, x := range id[:8] {
		b.WriteByte('a' + x%26)
	}
	return Structure(b.String())
}

// IsCustom tells the key of a strategy an admin built.
func IsCustom(s Structure) bool { return customKey.MatchString(string(s)) }

// Check tells the first field that breaks a rule.
func (c CustomStrategy) Check() error {
	bad := func(field string) error { return &InvalidCustomError{Field: field} }
	name := strings.TrimSpace(c.Name)
	switch {
	case !IsCustom(c.Key):
		return bad("key")
	case utf8.RuneCountInString(name) < MinNameLength || utf8.RuneCountInString(name) > MaxNameLength || !printable(name):
		return bad("name")
	case utf8.RuneCountInString(c.Description) > MaxDescription || !printable(strings.ReplaceAll(c.Description, "\n", " ")):
		return bad("description")
	}
	return c.Template.check()
}

// printable refuses control characters and invisible formatting ones, such
// as a right-to-left override, that would disguise what users read.
func printable(s string) bool {
	for _, r := range s {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return false
		}
	}
	return utf8.ValidString(s)
}

func (t Template) check() error {
	bad := func(field string) error { return &InvalidCustomError{Field: field} }
	if len(t.Legs) == 0 || len(t.Legs) > MaxCustomLegs {
		return bad("legs")
	}
	options, later := 0, false
	for i, l := range t.Legs {
		field := fmt.Sprintf("legs.%d", i)
		switch {
		case l.Side != Buy && l.Side != Sell:
			return bad(field + ".side")
		case l.Instrument != Call && l.Instrument != Put && l.Instrument != Stock:
			return bad(field + ".instrument")
		case l.Ratio < 1 || l.Ratio > MaxRatio:
			return bad(field + ".ratio")
		}
		if l.Instrument == Stock {
			if l.Later || l.Strike != "" || l.Value != 0 {
				return bad(field + ".strike")
			}
			continue
		}
		options++
		later = later || l.Later
		switch l.Strike {
		case ByDelta:
			if !(l.Value >= 0.01 && l.Value <= 0.99) {
				return bad(field + ".value")
			}
		case ByDistance:
			if !(l.Value >= -0.5 && l.Value <= 0.5) {
				return bad(field + ".value")
			}
		case AtTheMoney:
			if l.Value != 0 {
				return bad(field + ".value")
			}
		case FromLeg:
			if l.From < 0 || l.From >= i || t.Legs[l.From].Instrument == Stock {
				return bad(field + ".from")
			}
			if !(l.Value >= -0.5 && l.Value <= 0.5) {
				return bad(field + ".value")
			}
		default:
			return bad(field + ".strike")
		}
	}
	if options == 0 {
		return bad("legs")
	}
	for _, r := range t.Regimes {
		if !slices.Contains([]chart.Regime{chart.Uptrend, chart.BullishReversal, chart.Downtrend, chart.BearishReversal, chart.Range}, r) {
			return bad("regimes")
		}
	}
	for _, b := range t.Brackets {
		if b != Low && b != Middle && b != High {
			return bad("brackets")
		}
	}
	if t.Direction != "" && t.Direction != chart.Bullish && t.Direction != chart.Bearish {
		return bad("direction")
	}
	if !t.Expiry.valid() {
		return bad("expiry")
	}
	if later && !t.LaterExpiry.valid() || !later && t.LaterExpiry != (Window{}) {
		return bad("later_expiry")
	}
	switch {
	case !(t.TakeProfit >= 0 && t.TakeProfit <= 1):
		return bad("take_profit")
	case !(t.StopLoss >= 0 && t.StopLoss <= 1):
		return bad("stop_loss")
	case t.ExitSessions < 0 || t.ExitSessions > 60 || t.ExitSessions >= t.Expiry.Farthest:
		return bad("exit_sessions")
	}
	return nil
}

func (w Window) valid() bool {
	return w.Nearest >= 1 && w.Nearest <= w.Typical && w.Typical <= w.Farthest && w.Farthest <= 250
}

// fits tells whether the situation calls for the strategy.
func (t Template) fits(s Situation, trigger *chart.Setup) bool {
	bracket := BracketOf(s.Rank, s.Rules)
	switch {
	case len(t.Regimes) > 0 && !slices.Contains(t.Regimes, s.Chart.Regime):
		return false
	case len(t.Brackets) > 0 && !slices.Contains(t.Brackets, bracket):
		return false
	case t.Direction != "" && (trigger == nil || trigger.Direction != t.Direction):
		return false
	case t.BeforeResults && !resultsAhead(s):
		return false
	}
	return true
}

func (t Template) laterLegs() bool {
	return slices.ContainsFunc(t.Legs, func(l LegTemplate) bool { return l.Later })
}

// custom returns the custom strategy of a key among the rules.
func (r Rules) custom(s Structure) (CustomStrategy, bool) {
	i := slices.IndexFunc(r.Customs, func(c CustomStrategy) bool { return c.Key == s })
	if i < 0 {
		return CustomStrategy{}, false
	}
	return r.Customs[i], true
}

// fromTemplate builds the legs of a template on the menu, in their order.
func (m menu) fromTemplate(t Template) (Position, bool) {
	var out Position
	for _, l := range t.Legs {
		if l.Instrument == Stock {
			stock := m.stock
			stock.Side, stock.Quantity = l.Side, l.Ratio
			out = append(out, stock)
			continue
		}
		on := m
		if l.Later {
			if m.later == nil {
				return nil, false
			}
			on = *m.later
		}
		kind := pricing.Call
		if l.Instrument == Put {
			kind = pricing.Put
		}
		var o market.OptionQuote
		var ok bool
		switch l.Strike {
		case ByDelta:
			var found Leg
			if found, ok = on.find(l.Side, kind, l.Value, 0, math.Inf(1)); ok {
				o, ok = on.at(kind, found.Strike)
			}
		case ByDistance:
			o, ok = on.nearest(kind, m.spot*(1+l.Value))
		case AtTheMoney:
			o, ok = on.nearest(kind, m.spot)
		case FromLeg:
			o, ok = on.nearest(kind, out[l.From].Strike*(1+l.Value))
		}
		if !ok {
			return nil, false
		}
		if l.Later {
			out = append(out, m.laterLeg(l.Side, o, l.Ratio))
		} else {
			out = append(out, legOf(l.Side, o, l.Ratio))
		}
	}
	return out, true
}
