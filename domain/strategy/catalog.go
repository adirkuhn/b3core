package strategy

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"
)

var (
	// ErrUnknownStrategy means no strategy of the catalog has that name.
	ErrUnknownStrategy = errors.New("strategy: unknown strategy")
	// ErrInvalidConfig means a configuration names a parameter the strategy
	// does not have or gives one a value out of its limits.
	ErrInvalidConfig = errors.New("strategy: invalid configuration")
)

// InvalidConfigError tells which parameter of a configuration is wrong.
type InvalidConfigError struct {
	Structure Structure
	Parameter string
}

func (e *InvalidConfigError) Error() string {
	if e.Parameter == "" {
		return fmt.Sprintf("%v: %s", ErrInvalidConfig, e.Structure)
	}
	return fmt.Sprintf("%v: %s of %s", ErrInvalidConfig, e.Parameter, e.Structure)
}

func (e *InvalidConfigError) Unwrap() error { return ErrInvalidConfig }

// Family groups the strategies of the catalog.
type Family string

// The families of the catalog.
const (
	// Directional strategies earn on a move of the share.
	Directional Family = "directional"
	// Income strategies sell premium on a share held or wanted.
	Income Family = "income"
	// Volatility strategies earn on how far the share moves, not where.
	Volatility Family = "volatility"
	// Rate strategies lock a yield, whatever the share does.
	Rate Family = "rate"
	// Lines are the THLs, bought long and financed by sales.
	Lines Family = "lines"
	// Calendars mix expiries.
	Calendars Family = "calendars"
	// Built are the strategies admins built from leg templates.
	Built Family = "custom"
)

// ParameterKind tells how a parameter is read and shown.
type ParameterKind string

// The kinds of parameters.
const (
	// DeltaParameter is the size of a delta, between 0 and 1.
	DeltaParameter ParameterKind = "delta"
	// ShareParameter is a share of a price or a value: 0.05 is 5%.
	ShareParameter ParameterKind = "share"
	// SessionsParameter counts sessions of B3.
	SessionsParameter ParameterKind = "sessions"
	// DaysParameter counts calendar days.
	DaysParameter ParameterKind = "days"
	// RatioParameter multiplies: 2 is twice.
	RatioParameter ParameterKind = "ratio"
	// SwitchParameter is 1 for on and 0 for off.
	SwitchParameter ParameterKind = "switch"
)

// Parameter is a number of a strategy an admin may tune.
type Parameter struct {
	Key      string
	Kind     ParameterKind
	Default  float64
	Min, Max float64
}

// Descriptor tells what a strategy of the engine is and what may be tuned.
type Descriptor struct {
	Structure Structure
	Family    Family
	// UnlimitedLoss tells a strategy that sells a call alone.
	UnlimitedLoss bool
	Parameters    []Parameter
}

// Config is what an admin chose for a strategy. A parameter left out keeps
// its default.
type Config struct {
	Structure  Structure
	Enabled    bool
	Parameters map[string]float64
}

// Configs stores the configuration of the strategies, one for the platform.
type Configs interface {
	All(ctx context.Context) (map[Structure]Config, error)
	Save(ctx context.Context, c Config) error
	// Remove brings a strategy back to its defaults; it reports whether it
	// had a configuration.
	Remove(ctx context.Context, s Structure) (bool, error)
}

// families lists the strategies of each family in the order of the page.
var families = []struct {
	family     Family
	structures []Structure
}{
	{Directional, []Structure{BullCallSpread, BullPutSpread, BearPutSpread, BearCallSpread, CallBackspread, PutBackspread, Sigo,
		BrokenWingPut, Slide, MonsterSlide, Fence, LeveragedFence, BoosterVertical, BoosterReverse, LeveragedSeagull, LockedSeagull,
		PMCC, PMCP}},
	{Income, []Structure{CoveredCall, Collar, CoveredStrangle, CoveredStraddle, ShortPut, ProtectedShortCall, ITMGut, CoveredGut,
		TLAD, Atlas, StrangleLongPut}},
	{Volatility, []Structure{IronCondor, EquityButterfly, Hexabox, LongStraddle, LongStrangle, ShortStrangle, ShortStraddle}},
	{Rate, []Structure{RateTrade, Box}},
	{Lines, []Structure{THL, THLMesh, THLStraddle, THLStrangle}},
	{Calendars, []Structure{DiagonalBooster, ReverseDiagonalBooster, HorizontalCallBooster, HorizontalPutBooster, TimeSlide, SlideLeao}},
}

// Catalog lists every strategy the engine suggests, by family.
func Catalog() []Descriptor {
	var out []Descriptor
	for _, f := range families {
		for _, s := range f.structures {
			out = append(out, Descriptor{Structure: s, Family: f.family, UnlimitedLoss: SellsAlone(s),
				Parameters: slices.Clone(parameters[s])})
		}
	}
	return out
}

// Describe returns the descriptor of a strategy of the catalog.
func Describe(s Structure) (Descriptor, error) {
	for _, d := range Catalog() {
		if d.Structure == s {
			return d, nil
		}
	}
	return Descriptor{}, fmt.Errorf("%w: %s", ErrUnknownStrategy, s)
}

// Check tells a configuration that names an unknown parameter, one out of its
// limits, or another strategy.
func (d Descriptor) Check(c Config) error {
	if c.Structure != d.Structure {
		return &InvalidConfigError{Structure: d.Structure}
	}
	for key, value := range c.Parameters {
		i := slices.IndexFunc(d.Parameters, func(p Parameter) bool { return p.Key == key })
		if i < 0 {
			return &InvalidConfigError{Structure: d.Structure, Parameter: key}
		}
		if p := d.Parameters[i]; !(value >= p.Min && value <= p.Max) || p.Kind == SwitchParameter && value != 0 && value != 1 {
			return &InvalidConfigError{Structure: d.Structure, Parameter: key}
		}
	}
	values := tuning{d.Structure, c.Parameters}
	for _, pair := range ordered {
		lower, upper := pair[0], pair[1]
		if !d.has(lower) || !d.has(upper) {
			continue
		}
		if values.of(lower) > values.of(upper) || values.of(lower) == values.of(upper) && lower == "partial_at" {
			return &InvalidConfigError{Structure: d.Structure, Parameter: upper}
		}
	}
	return nil
}

func (d Descriptor) has(key string) bool {
	return slices.ContainsFunc(d.Parameters, func(p Parameter) bool { return p.Key == key })
}

// On tells whether the engine suggests a strategy: every one is on until an
// admin turns it off.
func (r Rules) On(s Structure) bool {
	c, ok := r.Strategies[s]
	return !ok || c.Enabled
}

// parameters are the numbers of each strategy an admin may tune.
var parameters = func() map[Structure][]Parameter {
	out := map[Structure][]Parameter{}
	for _, f := range families {
		for _, s := range f.structures {
			out[s] = parametersOf(s)
		}
	}
	return out
}()

// Record is what the engine did with a strategy: its ideas in the latest
// session of the scenarios, and the scenarios settled before, with those
// that earned.
type Record struct {
	// Session is the latest session with ideas.
	Session time.Time
	Ideas   int
	Settled int
	Won     int
}

// Records counts what the engine did with each strategy.
type Records interface {
	// Records returns the latest session with ideas, zero without any, and
	// the counts by strategy; a strategy left out has none.
	Records(ctx context.Context) (time.Time, map[Structure]Record, error)
}
