package fundamentals_test

import (
	"math"
	"testing"
	"time"

	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/fundamentals"
)

func d(y int, m time.Month, day int) time.Time { return calendar.Date(y, m, day) }

func flow(start, end time.Time, revenue, income fundamentals.Money) fundamentals.Flow {
	return fundamentals.Flow{Start: start, End: end, Revenue: revenue, NetIncome: income, ControllerIncome: income}
}

func TestTrailingTakesAYearOrAddsTheQuarters(t *testing.T) {
	year := flow(d(2025, 1, 1), d(2025, 12, 31), 1000, 100)
	if got, ok := fundamentals.Trailing([]fundamentals.Flow{year}); !ok || got != year {
		t.Errorf("year = %+v, %v", got, ok)
	}
	// Nine months of 2026 + 2025 − nine months of 2025.
	flows := []fundamentals.Flow{
		year,
		flow(d(2025, 1, 1), d(2025, 9, 30), 700, 60),
		flow(d(2026, 1, 1), d(2026, 9, 30), 900, 90),
		flow(d(2026, 7, 1), d(2026, 9, 30), 300, 30), // a single quarter is not used
	}
	got, ok := fundamentals.Trailing(flows)
	if !ok || got.Revenue != 1200 || got.NetIncome != 130 || !got.End.Equal(d(2026, 9, 30)) || !got.Start.Equal(d(2025, 10, 1)) {
		t.Errorf("trailing = %+v, %v", got, ok)
	}
	// Without the same months of the year before, the latest full year is used.
	got, ok = fundamentals.Trailing([]fundamentals.Flow{year, flow(d(2026, 1, 1), d(2026, 3, 31), 200, 20)})
	if !ok || got != year {
		t.Errorf("fallback = %+v, %v", got, ok)
	}
	if _, ok := fundamentals.Trailing(nil); ok {
		t.Error("nothing has no trailing year")
	}
}

func TestOutstandingSharesFixesCountsInThousands(t *testing.T) {
	c := fundamentals.Capital{Ordinary: 2028544, Preferred: 886884, TreasuryOrdinary: 52, TreasuryPreferred: 23}
	// 6,558,475 thousand reais at 2.29 a share is about 2.9 billion shares.
	on, pn := c.Outstanding(6_558_475_000, 2.29)
	if on != 2028492000 || pn != 886861000 {
		t.Errorf("shares = %d, %d", on, pn)
	}
	units := fundamentals.Capital{Ordinary: 7442231382, Preferred: 5446501379}
	if on, pn := units.Outstanding(110_129_000_000, 8.54); on != 7442231382 || pn != 5446501379 {
		t.Errorf("units = %d, %d", on, pn)
	}
	if on, _ := units.Outstanding(0, 0); on != 7442231382 {
		t.Errorf("without a profit = %d", on)
	}
}

func approx(t *testing.T, name string, m fundamentals.Metric, want float64, status fundamentals.Status) {
	t.Helper()
	if m.Status != status || m.Value == nil || math.Abs(*m.Value-want) > 1e-6 {
		t.Errorf("%s = %+v, want %v %s", name, m, want, status)
	}
}

func petrobras() fundamentals.Inputs {
	flows := []fundamentals.Flow{}
	for i, income := range []fundamentals.Money{50_000, 60_000, 70_000, 80_000, 90_000, 110_129} {
		y := 2020 + i
		flows = append(flows, fundamentals.Flow{Start: d(y, 1, 1), End: d(y, 12, 31), NetIncome: income + 500, ControllerIncome: income, ValueAdded: true})
	}
	last := &flows[len(flows)-1]
	last.Revenue, last.EBIT, last.DandA = 497_549, 145_628, -84_388
	last.InterestOnEquity, last.Dividends, last.EPS = 30_682, 10_554, 0
	return fundamentals.Inputs{
		Company: fundamentals.Company{Sector: "Petróleo e Gás"},
		Flows:   flows,
		Balance: fundamentals.Balance{End: d(2025, 12, 31), Cash: 35_608, Investments: 15_000, ShortDebt: 67_253, LongDebt: 316_772,
			Equity: 417_587, Minority: 1_801},
		// A thousand shares of each class, priced so that the company is worth 600,000.
		Shares: map[fundamentals.Class]int64{fundamentals.Ordinary: 1000, fundamentals.Preferred: 1000},
		Prices: map[fundamentals.Class]float64{fundamentals.Ordinary: 310, fundamentals.Preferred: 290},
	}
}

func TestEvaluateTheSixCriteria(t *testing.T) {
	got := fundamentals.Evaluate(petrobras(), fundamentals.DefaultThresholds())
	if got.MarketCap == nil || *got.MarketCap != 600_000 {
		t.Fatalf("market cap = %v", got.MarketCap)
	}
	m := got.Metrics
	approx(t, "dy", m[fundamentals.DividendYield], (30_682.0+10_554)/600_000, fundamentals.Pass)
	approx(t, "pe", m[fundamentals.PriceEarnings], 600_000.0/110_129, fundamentals.Pass)
	approx(t, "roe", m[fundamentals.ReturnOnEquity], 110_129.0/(417_587-1_801), fundamentals.Pass)
	approx(t, "margin", m[fundamentals.NetMargin], 110_629.0/497_549, fundamentals.Pass)
	approx(t, "debt", m[fundamentals.NetDebtToEBITDA], (67_253.0+316_772-35_608-15_000)/(145_628+84_388), fundamentals.Pass)
	approx(t, "cagr", m[fundamentals.ProfitGrowth], math.Pow(110_129.0/50_000, 1.0/5)-1, fundamentals.Pass)
	if got.Score != 6 || got.Applicable != 6 || !got.AsOf.Equal(d(2025, 12, 31)) {
		t.Errorf("score = %d of %d, as of %s", got.Score, got.Applicable, got.AsOf)
	}
}

func TestEvaluateFailsAndLeavesUnknownsOpen(t *testing.T) {
	in := petrobras()
	in.Flows[0].ControllerIncome = -10 // the base of the growth is a loss
	last := &in.Flows[len(in.Flows)-1]
	last.InterestOnEquity, last.Dividends = 0, 0
	delete(in.Prices, fundamentals.Preferred) // the other class takes the price of the ordinary
	got := fundamentals.Evaluate(in, fundamentals.DefaultThresholds())
	if *got.MarketCap != 620_000 {
		t.Errorf("market cap = %v", *got.MarketCap)
	}
	approx(t, "dy", got.Metrics[fundamentals.DividendYield], 0, fundamentals.Fail)
	if g := got.Metrics[fundamentals.ProfitGrowth]; g.Status != fundamentals.Unknown || g.Value != nil {
		t.Errorf("growth from a loss = %+v", g)
	}
	if got.Score != 4 || got.Applicable != 6 {
		t.Errorf("score = %d of %d", got.Score, got.Applicable)
	}
	in.Prices = nil
	if got := fundamentals.Evaluate(in, fundamentals.DefaultThresholds()); got.MarketCap != nil ||
		got.Metrics[fundamentals.PriceEarnings].Status != fundamentals.Unknown {
		t.Errorf("without prices = %+v", got)
	}
}

func TestBanksSkipMarginAndDebt(t *testing.T) {
	in := petrobras()
	in.Company.Sector = "Bancos"
	got := fundamentals.Evaluate(in, fundamentals.DefaultThresholds())
	for _, c := range []fundamentals.Criterion{fundamentals.NetMargin, fundamentals.NetDebtToEBITDA} {
		if m := got.Metrics[c]; m.Status != fundamentals.NotApplicable || m.Value != nil {
			t.Errorf("%s = %+v", c, m)
		}
	}
	if got.Applicable != 4 || got.Score != 4 {
		t.Errorf("score = %d of %d", got.Score, got.Applicable)
	}
}

func TestRankSumsThePositions(t *testing.T) {
	value := func(v float64) fundamentals.Metric { return fundamentals.Metric{Value: &v} }
	row := func(dy, pe, roe, margin, debt float64) fundamentals.Evaluation {
		return fundamentals.Evaluation{Metrics: map[fundamentals.Criterion]fundamentals.Metric{
			fundamentals.DividendYield: value(dy), fundamentals.PriceEarnings: value(pe), fundamentals.ReturnOnEquity: value(roe),
			fundamentals.NetMargin: value(margin), fundamentals.NetDebtToEBITDA: value(debt)}}
	}
	// The second is best on everything; the third lacks a margin, which counts as last.
	rows := []fundamentals.Evaluation{row(0.06, 10, 0.12, 0.10, 2), row(0.09, 5, 0.20, 0.30, -1), row(0.07, 8, 0.15, 0, 1)}
	delete(rows[2].Metrics, fundamentals.NetMargin)
	got := fundamentals.Rank(rows)
	// Positions: first 3+3+3+2+3 = 14, second 1+1+1+1+1 = 5, third 2+2+2+3+2 = 11.
	if len(got) != 3 || got[0] != 14 || got[1] != 5 || got[2] != 11 {
		t.Errorf("rank = %v", got)
	}
}

// A loss over a negative equity, or a margin over no revenue, would look
// like a good ratio: the screener cannot read those.
func TestRatiosOverNoBaseAreUnknown(t *testing.T) {
	in := petrobras()
	last := &in.Flows[len(in.Flows)-1]
	last.ControllerIncome, last.NetIncome, last.Revenue = -50_000, -60_000, -1
	in.Balance.Equity = -100_000
	got := fundamentals.Evaluate(in, fundamentals.DefaultThresholds())
	for _, c := range []fundamentals.Criterion{fundamentals.ReturnOnEquity, fundamentals.NetMargin} {
		if m := got.Metrics[c]; m.Status != fundamentals.Unknown || m.Value != nil {
			t.Errorf("%s = %+v", c, m)
		}
	}
}

// AXIA files its count in thousands. Its last twelve months earned far more
// than its last year, so the check must use the profit and the profit per
// share of the same year.
func TestSharesOfUseOneYear(t *testing.T) {
	flows := []fundamentals.Flow{
		{Start: d(2025, 1, 1), End: d(2025, 12, 31), ControllerIncome: 6_558_475_000, EPS: 2.29},
		{Start: d(2025, 1, 1), End: d(2025, 9, 30), ControllerIncome: -7_127_116_000},
		{Start: d(2026, 1, 1), End: d(2026, 9, 30), ControllerIncome: 4_931_662_000},
	}
	c := fundamentals.Capital{Ordinary: 2_372_787, Preferred: 449_179}
	if on, pn := fundamentals.SharesOf(flows, c); on != 2_372_787_000 || pn != 449_179_000 {
		t.Errorf("shares = %d, %d", on, pn)
	}
	// Without a year with a profit per share the count stays as filed.
	if on, pn := fundamentals.SharesOf(flows[1:], c); on != 2_372_787 || pn != 449_179 {
		t.Errorf("without a year = %d, %d", on, pn)
	}
}

func TestTrailingKnowsTheValueAddedOnlyFromAllItsParts(t *testing.T) {
	year := fundamentals.Flow{Start: d(2025, 1, 1), End: d(2025, 12, 31), DandA: -10, ValueAdded: true}
	ytd := fundamentals.Flow{Start: d(2026, 1, 1), End: d(2026, 3, 31), DandA: -3, ValueAdded: true}
	before := fundamentals.Flow{Start: d(2025, 1, 1), End: d(2025, 3, 31), DandA: -2, ValueAdded: true}
	if got, _ := fundamentals.Trailing([]fundamentals.Flow{year, ytd, before}); got.DandA != -11 || !got.ValueAdded {
		t.Errorf("trailing = %+v", got)
	}
	before.ValueAdded = false
	if got, _ := fundamentals.Trailing([]fundamentals.Flow{year, ytd, before}); got.ValueAdded {
		t.Errorf("trailing with a part unknown = %+v", got)
	}
}

func TestWithoutTheValueAddedDividendsAndEBITDAAreUnknown(t *testing.T) {
	in := petrobras()
	in.Flows[len(in.Flows)-1].ValueAdded = false
	got := fundamentals.Evaluate(in, fundamentals.DefaultThresholds())
	for _, c := range []fundamentals.Criterion{fundamentals.DividendYield, fundamentals.NetDebtToEBITDA} {
		if m := got.Metrics[c]; m.Status != fundamentals.Unknown || m.Value != nil {
			t.Errorf("%s = %+v", c, m)
		}
	}
}
