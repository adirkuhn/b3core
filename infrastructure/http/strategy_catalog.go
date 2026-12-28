package httpapi

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	appstrategy "github.com/adirkuhn/b3core/application/strategy"
	"github.com/adirkuhn/b3core/domain/strategy"
)

type strategyParameterView struct {
	Key     string   `json:"key"`
	Kind    string   `json:"kind"`
	Default float64  `json:"default"`
	Min     float64  `json:"min"`
	Max     float64  `json:"max"`
	Value   *float64 `json:"value,omitempty"`
}

type catalogStrategyView struct {
	Structure     string                  `json:"structure"`
	Family        string                  `json:"family"`
	UnlimitedLoss bool                    `json:"unlimited_loss"`
	Enabled       bool                    `json:"enabled"`
	Configured    bool                    `json:"configured"`
	Parameters    []strategyParameterView `json:"parameters"`
	Custom        *customStrategyView     `json:"custom,omitempty"`
	Record        *strategyRecordView     `json:"record,omitempty"`
}

type strategyRecordView struct {
	Session string `json:"session,omitempty"`
	Ideas   int    `json:"ideas"`
	Settled int    `json:"settled"`
	Won     int    `json:"won"`
}

func viewRecord(r *strategy.Record) *strategyRecordView {
	if r == nil {
		return nil
	}
	v := &strategyRecordView{Ideas: r.Ideas, Settled: r.Settled, Won: r.Won}
	if !r.Session.IsZero() {
		v.Session = formatDate(r.Session)
	}
	return v
}

type strategyConfigBody struct {
	Enabled    *bool              `json:"enabled" validate:"required"`
	Parameters map[string]float64 `json:"parameters" validate:"max=32,dive,keys,min=1,max=64,endkeys"`
}

func viewCatalogStrategy(e appstrategy.CatalogEntry) catalogStrategyView {
	v := catalogStrategyView{Structure: string(e.Structure), Family: string(e.Family), UnlimitedLoss: e.UnlimitedLoss,
		Enabled: e.Config.Enabled, Configured: e.Configured, Parameters: []strategyParameterView{}, Custom: viewCustomStrategy(e.Custom),
		Record: viewRecord(e.Record)}
	for _, p := range e.Parameters {
		pv := strategyParameterView{Key: p.Key, Kind: string(p.Kind), Default: p.Default, Min: p.Min, Max: p.Max}
		if value, ok := e.Config.Parameters[p.Key]; ok {
			pv.Value = &value
		}
		v.Parameters = append(v.Parameters, pv)
	}
	return v
}

func (d Admin) listStrategies(c *gin.Context) {
	found, err := d.Strategies.List(c.Request.Context())
	if err != nil {
		d.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, list[catalogStrategyView]{Items: mapped(found, viewCatalogStrategy)})
}

func (d Admin) getStrategy(c *gin.Context) {
	found, err := d.Strategies.Get(c.Request.Context(), strategy.Structure(c.Param("strategy")))
	if err != nil {
		d.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, viewCatalogStrategy(found))
}

func (d Admin) configureStrategy(c *gin.Context) {
	var body strategyConfigBody
	if !decode(c, &body) {
		return
	}
	got, err := d.ConfigureStrategy.Execute(c.Request.Context(), appstrategy.ConfigureStrategyInput{
		Structure: strategy.Structure(c.Param("strategy")), Enabled: *body.Enabled, Parameters: body.Parameters, Origin: originOf(c)})
	var invalid *strategy.InvalidConfigError
	if errors.As(err, &invalid) {
		field := "parameters"
		if invalid.Parameter != "" {
			field += "." + invalid.Parameter
		}
		abort(c, http.StatusBadRequest, "VALIDATION_FAILED", fieldError{field, "INVALID_VALUE"})
		return
	}
	if err != nil {
		d.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, viewCatalogStrategy(got))
}

func (d Admin) resetStrategy(c *gin.Context) {
	d.finish(c, d.ResetStrategy.Execute(c.Request.Context(), appstrategy.ResetStrategyInput{
		Structure: strategy.Structure(c.Param("strategy")), Origin: originOf(c)}))
}
