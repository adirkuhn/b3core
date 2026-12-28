package httpapi_test

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	appstrategy "github.com/adirkuhn/b3core/application/strategy"
	"github.com/adirkuhn/b3core/domain/strategy"
)

type (
	fakeCatalog       struct{ *adminFakes }
	fakeConfigure     struct{ *adminFakes }
	fakeResetStrategy struct{ *adminFakes }
)

func sampleEntry() appstrategy.CatalogEntry {
	return appstrategy.CatalogEntry{
		Descriptor: strategy.Descriptor{Structure: strategy.ShortStrangle, Family: strategy.Volatility, UnlimitedLoss: true,
			Parameters: []strategy.Parameter{{Key: "sold_delta", Kind: strategy.DeltaParameter, Default: 0.2, Min: 0.05, Max: 0.45}}},
		Config:     strategy.Config{Structure: strategy.ShortStrangle, Enabled: false, Parameters: map[string]float64{"sold_delta": 0.25}},
		Configured: true,
		Record:     &strategy.Record{Session: time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC), Ideas: 12, Settled: 40, Won: 30},
	}
}

func (f fakeCatalog) List(context.Context) ([]appstrategy.CatalogEntry, error) {
	plain := appstrategy.CatalogEntry{Descriptor: strategy.Descriptor{Structure: strategy.Box, Family: strategy.Rate},
		Config: strategy.Config{Structure: strategy.Box, Enabled: true}}
	return []appstrategy.CatalogEntry{sampleEntry(), plain}, f.err
}

func (f fakeCatalog) Get(context.Context, strategy.Structure) (appstrategy.CatalogEntry, error) {
	return sampleEntry(), f.err
}

func (f fakeConfigure) Execute(_ context.Context, in appstrategy.ConfigureStrategyInput) (appstrategy.CatalogEntry, error) {
	f.configured = in
	return sampleEntry(), f.err
}

func (f fakeResetStrategy) Execute(_ context.Context, in appstrategy.ResetStrategyInput) error {
	f.resetOne = in
	return f.err
}

func TestAnAdminConfiguresAStrategy(t *testing.T) {
	f := &adminFakes{}
	w := httptest.NewRecorder()
	adminRouter(t, platformAdmin(), f).ServeHTTP(w, withSession(jsonRequest("PUT", "/api/v1/admin/strategies/short_strangle/config",
		`{"enabled":false,"parameters":{"sold_delta":0.25}}`)))
	if w.Code != 200 || f.configured.Structure != strategy.ShortStrangle || f.configured.Enabled ||
		f.configured.Parameters["sold_delta"] != 0.25 || f.configured.Origin.ActorURI == "" {
		t.Fatalf("got %d %s, input %+v", w.Code, w.Body, f.configured)
	}
	if !strings.Contains(w.Body.String(), `"value":0.25`) ||
		!strings.Contains(w.Body.String(), `"record":{"session":"2026-12-18","ideas":12,"settled":40,"won":30}`) {
		t.Errorf("body = %s", w.Body)
	}
	w = httptest.NewRecorder()
	adminRouter(t, platformAdmin(), f).ServeHTTP(w, withSession(jsonRequest("DELETE", "/api/v1/admin/strategies/box/config", "")))
	if w.Code != 204 || f.resetOne.Structure != strategy.Box {
		t.Errorf("reset: %d, %+v", w.Code, f.resetOne)
	}
	// A parameter out of its limits names its field.
	w = httptest.NewRecorder()
	adminRouter(t, platformAdmin(), &adminFakes{err: &strategy.InvalidConfigError{Structure: strategy.Box, Parameter: "x"}}).
		ServeHTTP(w, withSession(jsonRequest("PUT", "/api/v1/admin/strategies/box/config", `{"enabled":true,"parameters":{"x":9}}`)))
	if w.Code != 400 || !strings.Contains(w.Body.String(), `"field":"parameters.x"`) {
		t.Errorf("invalid parameter: %d %s", w.Code, w.Body)
	}
	// Too many parameters are refused before the use case.
	var many strings.Builder
	many.WriteString(`{"enabled":true,"parameters":{`)
	for i := range 33 {
		if i > 0 {
			many.WriteString(",")
		}
		many.WriteString(`"p` + strings.Repeat("x", i) + `":1`)
	}
	many.WriteString(`}}`)
	f = &adminFakes{}
	w = httptest.NewRecorder()
	adminRouter(t, platformAdmin(), f).ServeHTTP(w, withSession(jsonRequest("PUT", "/api/v1/admin/strategies/box/config", many.String())))
	if w.Code != 400 || f.configured.Structure != "" {
		t.Errorf("33 parameters: %d %s", w.Code, w.Body)
	}
}
