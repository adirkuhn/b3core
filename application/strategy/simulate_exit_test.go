package strategy_test

import (
	"context"
	"errors"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	appstrategy "github.com/adirkuhn/b3core/application/strategy"
	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/identity"
	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/strategy"
)

func exitInput() appstrategy.SimulateExitInput {
	return appstrategy.SimulateExitInput{User: identity.Identity{TenantID: uuid.New()}, Structure: strategy.BullCallSpread, Spot: 40,
		From: session, Day: calendar.Date(2027, 1, 8), Expiry: calendar.Date(2027, 1, 15),
		Legs: strategy.Position{{Side: strategy.Buy, Instrument: strategy.Call, Strike: 40, Price: 1.2, Quantity: 1},
			{Side: strategy.Sell, Instrument: strategy.Call, Strike: 44, Price: 0.2, Quantity: 1}}}
}

func TestAnExitIsSimulatedAtTheSelicAndFeesOfTheSettings(t *testing.T) {
	tx, input := &transactor{}, exitInput()
	got, err := appstrategy.NewSimulateExit(tx, &marketData{}, appstrategy.RuleSource{Settings: settingsStub{}}).Execute(t.Context(), input)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(tx.tenants, input.User.TenantID) || !got.Days[0].Equal(session) || !got.Days[len(got.Days)-1].Equal(input.Expiry) {
		t.Errorf("tenants %v, days %v", tx.tenants, got.Days)
	}
	want, _ := strategy.Exit{Legs: input.Legs, Spot: 40, From: session, Day: input.Day, Expiry: input.Expiry, Selic: 0.15,
		Charges: strategy.DefaultRules.Fees.For(strategy.BullCallSpread)}.Simulate()
	if len(got.Points) != len(want) || len(got.Unpriced) != 0 {
		t.Fatalf("%d points, want %d, unpriced %v", len(got.Points), len(want), got.Unpriced)
	}
	for i := range want {
		if math.Abs(got.Points[i].Profit-want[i].Profit) > 1e-9 || got.Points[i].Fees <= 0 {
			t.Fatalf("point %d = %+v, want %+v", i, got.Points[i], want[i])
		}
	}
}

func TestAnExitNeedsLegsAndDaysInOrder(t *testing.T) {
	uc := appstrategy.NewSimulateExit(&transactor{}, &marketData{}, appstrategy.RuleSource{Settings: settingsStub{}})
	for name, change := range map[string]func(*appstrategy.SimulateExitInput){
		"a day before the prices":    func(in *appstrategy.SimulateExitInput) { in.Day = session.AddDate(0, 0, -1) },
		"a day after the expiry":     func(in *appstrategy.SimulateExitInput) { in.Day = in.Expiry.AddDate(0, 0, 1) },
		"an expiry before the price": func(in *appstrategy.SimulateExitInput) { in.Expiry, in.Day = session.AddDate(0, 0, -1), session },
		"an expiry too far":          func(in *appstrategy.SimulateExitInput) { in.Expiry = session.AddDate(20, 0, 0) },
		"a later leg that is not later": func(in *appstrategy.SimulateExitInput) {
			in.Legs[0].Later = &strategy.Later{Expiry: in.Expiry}
		},
		"a later leg too far": func(in *appstrategy.SimulateExitInput) {
			in.Legs[0].Later = &strategy.Later{Expiry: session.AddDate(20, 0, 0)}
		},
	} {
		input := exitInput()
		change(&input)
		if _, err := uc.Execute(t.Context(), input); !errors.Is(err, strategy.ErrInvalidExit) {
			t.Errorf("%s: %v", name, err)
		}
	}
	for name, legs := range map[string]strategy.Position{
		"no option": {{Side: strategy.Buy, Instrument: strategy.Stock, Price: 40, Quantity: 1}},
		"no strike": {{Side: strategy.Buy, Instrument: strategy.Call, Price: 1, Quantity: 1}},
	} {
		input := exitInput()
		input.Legs = legs
		if _, err := uc.Execute(t.Context(), input); !errors.Is(err, strategy.ErrInvalidLegs) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

type noRate struct{ marketData }

func (*noRate) RateOn(context.Context, time.Time) (market.Rate, error) {
	return market.Rate{}, market.ErrNoRate
}

func TestAnExitWithoutARateFails(t *testing.T) {
	uc := appstrategy.NewSimulateExit(&transactor{}, &noRate{}, appstrategy.RuleSource{Settings: settingsStub{}})
	if _, err := uc.Execute(t.Context(), exitInput()); !errors.Is(err, market.ErrNoRate) {
		t.Errorf("Execute() = %v", err)
	}
}
