package tui

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/adirkuhn/b3core/tools/winbot/domain/market"
	"github.com/adirkuhn/b3core/tools/winbot/domain/risk"
	"github.com/adirkuhn/b3core/tools/winbot/infrastructure/config"
)

// field is one setting of winbot.yaml, or an API key, as the app edits it.
type field struct {
	section string
	label   string
	// path names the setting in winbot.yaml; empty for an API key.
	path string
	// risk settings apply at once when flat; the rest on the next start.
	risk bool
	// choices, when set, are the only values; enter moves to the next one.
	// options gives them from the settings, when they depend on it.
	choices []string
	options func(config.Settings) []string
	// detail, when set, tells more of the value, such as what it changes.
	detail func(config.Settings) string
	// key names the provider of an API key field, kept in the Credential
	// Manager and never in the file.
	key string
	// frame names the frame of a row of sign boxes.
	frame string
	get   func(config.Settings) string
	set   func(*config.Settings, string) error
}

func text(section, label, path string, ptr func(*config.Settings) *string) field {
	return field{section: section, label: label, path: path,
		get: func(s config.Settings) string { return *ptr(&s) },
		set: func(s *config.Settings, v string) error { *ptr(s) = v; return nil }}
}

func choice(section, label, path string, choices []string, ptr func(*config.Settings) *string) field {
	f := text(section, label, path, ptr)
	f.choices = choices
	return f
}

func moneyText(section, label, path string, ptr func(*config.Settings) *string) field {
	return field{section: section, label: label, path: path, risk: true,
		get: func(s config.Settings) string { return *ptr(&s) },
		set: func(s *config.Settings, v string) error {
			if _, err := risk.ParseMoney(v); err != nil {
				return err
			}
			*ptr(s) = v
			return nil
		}}
}

func whole(section, label, path string, isRisk bool, ptr func(*config.Settings) *int) field {
	return field{section: section, label: label, path: path, risk: isRisk,
		get: func(s config.Settings) string { return strconv.Itoa(*ptr(&s)) },
		set: func(s *config.Settings, v string) error {
			n, err := strconv.Atoi(v)
			if err != nil {
				return fmt.Errorf("%q is not a whole number", v)
			}
			*ptr(s) = n
			return nil
		}}
}

func whole64(section, label, path string, isRisk bool, ptr func(*config.Settings) *int64) field {
	return field{section: section, label: label, path: path, risk: isRisk,
		get: func(s config.Settings) string { return strconv.FormatInt(*ptr(&s), 10) },
		set: func(s *config.Settings, v string) error {
			n, err := strconv.ParseInt(v, 10, 64)
			if err != nil {
				return fmt.Errorf("%q is not a whole number", v)
			}
			*ptr(s) = n
			return nil
		}}
}

func number(section, label, path string, ptr func(*config.Settings) *float64) field {
	f := plainNumber(section, label, path, ptr)
	f.risk = true
	return f
}

// plainNumber is a number that applies on the next start.
func plainNumber(section, label, path string, ptr func(*config.Settings) *float64) field {
	return field{section: section, label: label, path: path,
		get: func(s config.Settings) string { return strconv.FormatFloat(*ptr(&s), 'f', -1, 64) },
		set: func(s *config.Settings, v string) error {
			n, err := strconv.ParseFloat(strings.ReplaceAll(v, ",", "."), 64)
			if err != nil {
				return fmt.Errorf("%q is not a number", v)
			}
			*ptr(s) = n
			return nil
		}}
}

// list edits a list as values split by commas.
func list(section, label, path string, ptr func(*config.Settings) *[]string) field {
	return field{section: section, label: label, path: path,
		get: func(s config.Settings) string { return strings.Join(*ptr(&s), ", ") },
		set: func(s *config.Settings, v string) error { *ptr(s) = split(v); return nil }}
}

func split(v string) []string {
	out := []string{}
	for _, item := range strings.Split(v, ",") {
		if item = strings.TrimSpace(item); item != "" {
			out = append(out, item)
		}
	}
	return out
}

// signNames are the signs a frame may be read by, in the order of its boxes.
var signNames = []string{"trend", "momentum", "vwap", "structure", "volume", "pullback", "cross", "larry91", "orb", "bollinger", "donchian", "rsi2", "vwap_touch", "rsi_break", "level_break", "level_reject", "upbar", "upbar_close", "just", "level_bar", "velez"}

// boxes is how many boxes a frame row has: on or off, then one a sign.
var boxes = 1 + len(signNames)

// signs is the row of one frame: whether it is on, then a box a sign.
func signs(frame market.Timeframe) field {
	name := frame.String()
	return field{section: "Signals", label: "signs of " + name, path: "signals.frames." + name, frame: name,
		get: func(s config.Settings) string {
			if checks, on := s.Signals.Frames[name]; on {
				return strings.Join(checks, ", ")
			}
			return "off"
		},
		set: func(s *config.Settings, v string) error {
			frames := make(map[string][]string, len(s.Signals.Frames))
			for k, x := range s.Signals.Frames {
				frames[k] = x
			}
			if checks := split(v); len(checks) == 0 || strings.EqualFold(v, "off") {
				delete(frames, name)
			} else {
				frames[name] = checks
			}
			s.Signals.Frames = frames
			return nil
		}}
}

// errLastSign refuses to take the last sign off a frame that is on.
var errLastSign = errors.New("a frame on needs a sign: turn the frame off instead")

// flip is the value of a frame row after its box is flipped: box 0 turns the
// frame on or off, the others mark a sign or take it off. A frame turned on
// again takes the signs it had, kept, or those of the defaults; a sign
// marked in a frame off turns it on with that sign alone.
func flip(s config.Settings, frame string, box int, kept []string) (string, error) {
	checks, on := s.Signals.Frames[frame]
	if box == 0 {
		if on {
			return "off", nil
		}
		if len(kept) == 0 {
			kept = config.Default().Signals.Frames[frame]
		}
		if len(kept) == 0 {
			kept = []string{"trend"}
		}
		return strings.Join(kept, ", "), nil
	}
	sign := signNames[box-1]
	marked := map[string]bool{}
	if on {
		for _, c := range checks {
			marked[c] = true
		}
	}
	marked[sign] = !marked[sign]
	var out []string
	for _, name := range signNames {
		if marked[name] {
			out = append(out, name)
		}
	}
	if len(out) == 0 {
		return "", errLastSign
	}
	return strings.Join(out, ", "), nil
}

// row draws a frame row, with the box at the cursor, if any, marked.
func row(s config.Settings, frame string, cursor int) string {
	checks, on := s.Signals.Frames[frame]
	marked := map[string]bool{}
	for _, c := range checks {
		marked[c] = true
	}
	state := "[off]"
	if on {
		state = "[on] "
	}
	cells := []string{state}
	for _, name := range signNames {
		box := "[ ] "
		if on && marked[name] {
			box = "[x] "
		}
		cells = append(cells, box+name)
	}
	for i := range cells {
		mark := " "
		if i == cursor {
			mark = "›"
		}
		cells[i] = mark + cells[i]
	}
	return strings.Join(cells, " ")
}

func apiKey(provider, label string) field {
	return field{section: "Advisor", label: label, key: provider}
}

var frameNames = []string{"5s", "30s", "1m", "2m", "5m", "15m", "30m", "60m"}

var fields = func() []field {
	f := []field{
		strategy(),
		choice("General", "mode", "mode", []string{config.Simulation, config.Live, config.Replay}, func(s *config.Settings) *string { return &s.Mode }),
		text("General", "symbol (auto or WING27)", "symbol", func(s *config.Settings) *string { return &s.Symbol }),
		whole("General", "roll days before expiry", "roll_days", false, func(s *config.Settings) *int { return &s.RollDays }),
		text("General", "data folder", "data_dir", func(s *config.Settings) *string { return &s.DataDir }),
		whole("General", "cooldown minutes", "cooldown_minutes", false, func(s *config.Settings) *int { return &s.CooldownMinutes }),

		moneyText("Risk", "risk per trade (R$)", "risk.risk_per_trade", func(s *config.Settings) *string { return &s.Risk.RiskPerTrade }),
		moneyText("Risk", "max daily loss (R$)", "risk.max_daily_loss", func(s *config.Settings) *string { return &s.Risk.MaxDailyLoss }),
		moneyText("Risk", "daily target (R$, 0 = off)", "risk.daily_target", func(s *config.Settings) *string { return &s.Risk.DailyTarget }),
		whole("Risk", "max contracts", "risk.max_contracts", true, func(s *config.Settings) *int { return &s.Risk.MaxContracts }),
		whole("Risk", "max trades a day", "risk.max_trades", true, func(s *config.Settings) *int { return &s.Risk.MaxTrades }),
		whole("Risk", "max losses in a row", "risk.max_consecutive_losses", true, func(s *config.Settings) *int { return &s.Risk.MaxConsecutiveLosses }),
		number("Risk", "reward to risk (3 = 1:3)", "risk.reward_risk", func(s *config.Settings) *float64 { return &s.Risk.RewardRisk }),
		moneyText("Risk", "cost per contract a side", "risk.cost_per_contract_side", func(s *config.Settings) *string { return &s.Risk.CostPerContractSide }),
		number("Risk", "stop: ATR multiplier", "risk.atr_multiplier", func(s *config.Settings) *float64 { return &s.Risk.ATRMultiplier }),
		whole64("Risk", "stop: minimum points", "risk.min_stop_points", true, func(s *config.Settings) *int64 { return &s.Risk.MinStopPoints }),
		whole64("Risk", "stop: maximum points", "risk.max_stop_points", true, func(s *config.Settings) *int64 { return &s.Risk.MaxStopPoints }),
		number("Risk", "partial at R (0 = off)", "risk.partial_r", func(s *config.Settings) *float64 { return &s.Risk.PartialR }),
		choice("Risk", "target", "risk.target_mode", []string{"r", "level", "room", "ladder", "none"}, func(s *config.Settings) *string { return &s.Risk.TargetMode }),
		choice("Risk", "stop", "risk.stop_mode", []string{"atr", "first_candle", "bar", "prev_bar", "range", "range_mid"}, func(s *config.Settings) *string { return &s.Risk.StopMode }),
		whole("Risk", "stop: points past the level or bar", "risk.stop_offset_points", true, func(s *config.Settings) *int { return &s.Risk.StopOffsetPoints }),
		whole64("Risk", "target in points (0 = by reward)", "risk.target_points", true, func(s *config.Settings) *int64 { return &s.Risk.TargetPoints }),
		whole64("Risk", "partial in points (0 = by R)", "risk.partial_points", true, func(s *config.Settings) *int64 { return &s.Risk.PartialPoints }),
		number("Risk", "stop to breakeven at R (0 = off)", "risk.breakeven_r", func(s *config.Settings) *float64 { return &s.Risk.BreakevenR }),
		number("Risk", "trailing stop from R (0 = off)", "risk.trail_r", func(s *config.Settings) *float64 { return &s.Risk.TrailR }),
		whole("Risk", "close after trigger bars (0 = off)", "risk.max_bars", false, func(s *config.Settings) *int { return &s.Risk.MaxBars }),
		whole("Risk", "trail behind bars (0 = off)", "risk.trail_bars", false, func(s *config.Settings) *int { return &s.Risk.TrailBars }),
		choice("Risk", "trail frame", "risk.trail_frame", append([]string{""}, frameNames...), func(s *config.Settings) *string { return &s.Risk.TrailFrame }),
		number("Risk", "regime min range % (0 = off)", "risk.regime_min_range_pct", func(s *config.Settings) *float64 { return &s.Risk.RegimeMinRangePct }),
		whole("Risk", "regime sessions", "risk.regime_days", false, func(s *config.Settings) *int { return &s.Risk.RegimeDays }),
		whole("Risk", "trail offset points", "risk.trail_offset_points", false, func(s *config.Settings) *int { return &s.Risk.TrailOffsetPoints }),
		whole("Risk", "pyramid adds (0 = off)", "risk.pyramid_adds", true, func(s *config.Settings) *int { return &s.Risk.PyramidAdds }),
		number("Risk", "pyramid step in R", "risk.pyramid_step_r", func(s *config.Settings) *float64 { return &s.Risk.PyramidStepR }),
		whole("Risk", "partial: contracts closed", "risk.partial_contracts", true, func(s *config.Settings) *int { return &s.Risk.PartialContracts }),

		text("Session", "open (HH:MM)", "session.open", func(s *config.Settings) *string { return &s.Session.Open }),
		text("Session", "close (HH:MM)", "session.close", func(s *config.Settings) *string { return &s.Session.Close }),
		whole("Session", "no entry, first minutes", "session.no_entry_first_minutes", false, func(s *config.Settings) *int { return &s.Session.NoEntryFirstMinutes }),
		whole("Session", "no entry, last minutes", "session.no_entry_last_minutes", false, func(s *config.Settings) *int { return &s.Session.NoEntryLastMinutes }),
		whole("Session", "flatten before close, minutes", "session.flatten_before_close_minutes", false, func(s *config.Settings) *int { return &s.Session.FlattenBeforeCloseMinutes }),
		list("Session", "blackouts (10:00-10:05, ...)", "session.blackouts", func(s *config.Settings) *[]string { return &s.Session.Blackouts }),
		list("Session", "holidays (2026-12-31, ...)", "session.holidays", func(s *config.Settings) *[]string { return &s.Session.Holidays }),

		choice("Signals", "trigger frame", "signals.trigger_frame", []string{"5s", "30s", "1m", "2m", "5m"}, func(s *config.Settings) *string { return &s.Signals.TriggerFrame }),
		choice("Signals", "stop frame", "signals.stop_frame", frameNames, func(s *config.Settings) *string { return &s.Signals.StopFrame }),
		choice("Signals", "side", "signals.side", []string{"both", "long", "short"}, func(s *config.Settings) *string { return &s.Signals.Side }),
		choice("Signals", "first candle", "signals.first_candle", []string{"1m", "5m", "15m", "30m", "60m"}, func(s *config.Settings) *string { return &s.Signals.FirstCandle }),
		plainNumber("Signals", "stretch: ATRs of 5m from VWAP (0 = off)", "signals.max_vwap_atr", func(s *config.Settings) *float64 { return &s.Signals.MaxVWAPATR }),
		plainNumber("Signals", "top/bottom: ATRs of 5m away (0 = off)", "signals.edge_atr", func(s *config.Settings) *float64 { return &s.Signals.EdgeATR }),
		whole("Signals", "top/bottom: 5m bars (0 = session)", "signals.edge_bars", false, func(s *config.Settings) *int { return &s.Signals.EdgeBars }),
		choice("Signals", "entry", "signals.entry", []string{"close", "break"}, func(s *config.Settings) *string { return &s.Signals.Entry }),
		plainNumber("Signals", "just: % from yesterday's close", "signals.just_percent", func(s *config.Settings) *float64 { return &s.Signals.JustPercent }),
		whole("Signals", "just: bars of the bottom/top", "signals.just_bars", false, func(s *config.Settings) *int { return &s.Signals.JustBars }),
		choice("Signals", "just: enter", "signals.just_mode", []string{"break", "confirm"}, func(s *config.Settings) *string { return &s.Signals.JustMode }),
		choice("Signals", "velez: position", "signals.velez_position", []string{"1", "3", "both"}, func(s *config.Settings) *string { return &s.Signals.VelezPosition }),
		plainNumber("Signals", "velez: squeeze, ATRs apart", "signals.velez_tight", func(s *config.Settings) *float64 { return &s.Signals.VelezTight }),
		plainNumber("Signals", "velez: hockey stick, ATRs apart", "signals.velez_wide", func(s *config.Settings) *float64 { return &s.Signals.VelezWide }),
		whole("Signals", "velez: bars a squeeze counts", "signals.velez_bars", false, func(s *config.Settings) *int { return &s.Signals.VelezBars }),
		whole("Signals", "orb: range minutes (0 = first 30)", "signals.orb_minutes", false, func(s *config.Settings) *int { return &s.Signals.OrbMinutes }),
		text("Signals", "orb: range start (HH:MM, empty = open)", "signals.orb_start", func(s *config.Settings) *string { return &s.Signals.OrbStart }),
		whole("Signals", "stretch: RSI 1m limit (0 = off)", "signals.rsi_limit", false, func(s *config.Settings) *int { return &s.Signals.RSILimit }),
	}
	for _, frame := range market.Frames {
		f = append(f, signs(frame))
	}
	f = append(f,
		choice("Advisor", "provider", "advisor.provider", []string{"claude", "gemini", "none"}, func(s *config.Settings) *string { return &s.Advisor.Provider }),
		text("Advisor", "model (empty = default)", "advisor.model", func(s *config.Settings) *string { return &s.Advisor.Model }),
		choice("Advisor", "effort (Claude)", "advisor.effort", []string{"low", "medium", "high", "xhigh", "max"}, func(s *config.Settings) *string { return &s.Advisor.Effort }),
		whole("Advisor", "min confidence %", "advisor.min_confidence", false, func(s *config.Settings) *int { return &s.Advisor.MinConfidence }),
		whole("Advisor", "timeout seconds", "advisor.timeout_seconds", false, func(s *config.Settings) *int { return &s.Advisor.TimeoutSeconds }),
		whole("Advisor", "ask again after a refusal, minutes", "advisor.cooldown_minutes", false, func(s *config.Settings) *int { return &s.Advisor.CooldownMinutes }),
		apiKey("claude", "Claude API key"),
		apiKey("gemini", "Gemini API key"),

		text("MetaTrader 5", "python", "mt5.python", func(s *config.Settings) *string { return &s.MT5.Python }),
		text("MetaTrader 5", "terminal64.exe (empty = the open one)", "mt5.terminal", func(s *config.Settings) *string { return &s.MT5.Terminal }),
		text("MetaTrader 5", "bridge script", "mt5.bridge", func(s *config.Settings) *string { return &s.MT5.Bridge }),
		whole("MetaTrader 5", "server offset minutes", "mt5.server_offset_minutes", false, func(s *config.Settings) *int { return &s.MT5.ServerOffsetMinutes }),
		whole("MetaTrader 5", "poll milliseconds", "mt5.poll_millis", false, func(s *config.Settings) *int { return &s.MT5.PollMillis }),
		whole("MetaTrader 5", "tick backlog minutes", "mt5.backlog_minutes", false, func(s *config.Settings) *int { return &s.MT5.BacklogMinutes }),
		whole("MetaTrader 5", "order deviation points", "mt5.deviation_points", false, func(s *config.Settings) *int { return &s.MT5.DeviationPoints }),

		whole64("Simulation", "slippage points", "simulation.slippage_points", false, func(s *config.Settings) *int64 { return &s.Simulate.SlippagePoints }),
	)
	return f
}()

// choicesOf are the values a choice may take with the settings.
func (f field) choicesOf(s config.Settings) []string {
	if f.options != nil {
		return f.options(s)
	}
	return f.choices
}

// next is the choice after the current one.
func (f field) next(s config.Settings) string {
	choices, current := f.choicesOf(s), f.get(s)
	for i, c := range choices {
		if c == current {
			return choices[(i+1)%len(choices)]
		}
	}
	return choices[0]
}

// strategy chooses the strategy that runs among those saved in winbot.yaml.
func strategy() field {
	return field{section: "General", label: "strategy", path: "strategy",
		options: func(s config.Settings) []string {
			names := make([]string, 0, len(s.Strategies))
			for n := range s.Strategies {
				names = append(names, n)
			}
			sort.Strings(names)
			return append([]string{"none"}, names...)
		},
		detail: func(s config.Settings) string { return s.Strategies[s.Strategy] },
		get: func(s config.Settings) string {
			if s.Strategy == "" {
				return "none"
			}
			return s.Strategy
		},
		set: func(s *config.Settings, v string) error { return s.With("strategy", v) }}
}
