package tui

import (
	"fmt"
	"strconv"

	"github.com/adirkuhn/b3core/tools/winbot/domain/risk"
	"github.com/adirkuhn/b3core/tools/winbot/infrastructure/config"
)

// field is one editable setting.
type field struct {
	label string
	risk  bool
	get   func(config.Settings) string
	set   func(*config.Settings, string) error
}

func moneyField(label string, ptr func(*config.Settings) *string) field {
	return field{label: label, risk: true,
		get: func(s config.Settings) string { return *ptr(&s) },
		set: func(s *config.Settings, v string) error {
			if _, err := risk.ParseMoney(v); err != nil {
				return err
			}
			*ptr(s) = v
			return nil
		}}
}

func intField(label string, isRisk bool, ptr func(*config.Settings) *int) field {
	return field{label: label, risk: isRisk,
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

func int64Field(label string, ptr func(*config.Settings) *int64) field {
	return field{label: label, risk: true,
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

func floatField(label string, ptr func(*config.Settings) *float64) field {
	return field{label: label, risk: true,
		get: func(s config.Settings) string { return strconv.FormatFloat(*ptr(&s), 'f', -1, 64) },
		set: func(s *config.Settings, v string) error {
			n, err := strconv.ParseFloat(v, 64)
			if err != nil {
				return fmt.Errorf("%q is not a number", v)
			}
			*ptr(s) = n
			return nil
		}}
}

func textField(label string, ptr func(*config.Settings) *string) field {
	return field{label: label,
		get: func(s config.Settings) string { return *ptr(&s) },
		set: func(s *config.Settings, v string) error { *ptr(s) = v; return nil }}
}

var fields = []field{
	moneyField("risk per trade (R$)", func(s *config.Settings) *string { return &s.Risk.RiskPerTrade }),
	moneyField("max daily loss (R$)", func(s *config.Settings) *string { return &s.Risk.MaxDailyLoss }),
	intField("max contracts", true, func(s *config.Settings) *int { return &s.Risk.MaxContracts }),
	intField("max trades a day", true, func(s *config.Settings) *int { return &s.Risk.MaxTrades }),
	intField("max losses in a row", true, func(s *config.Settings) *int { return &s.Risk.MaxConsecutiveLosses }),
	floatField("reward to risk (3 = 1:3)", func(s *config.Settings) *float64 { return &s.Risk.RewardRisk }),
	moneyField("cost per contract a side", func(s *config.Settings) *string { return &s.Risk.CostPerContractSide }),
	floatField("stop: ATR multiplier", func(s *config.Settings) *float64 { return &s.Risk.ATRMultiplier }),
	int64Field("stop: minimum points", func(s *config.Settings) *int64 { return &s.Risk.MinStopPoints }),
	int64Field("stop: maximum points", func(s *config.Settings) *int64 { return &s.Risk.MaxStopPoints }),
	intField("advisor: min confidence %", false, func(s *config.Settings) *int { return &s.Advisor.MinConfidence }),
	textField("advisor: provider", func(s *config.Settings) *string { return &s.Advisor.Provider }),
	textField("advisor: model", func(s *config.Settings) *string { return &s.Advisor.Model }),
	intField("cooldown minutes", false, func(s *config.Settings) *int { return &s.CooldownMinutes }),
	textField("mode", func(s *config.Settings) *string { return &s.Mode }),
	textField("symbol (auto or WING27)", func(s *config.Settings) *string { return &s.Symbol }),
}
