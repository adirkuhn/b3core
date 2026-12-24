package fundamentals_test

import (
	"math"
	"slices"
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
		// Each year pays the same: the average of five years is the last one.
		flows = append(flows, fundamentals.Flow{Start: d(y, 1, 1), End: d(y, 12, 31), NetIncome: income + 500, ControllerIncome: income,
			InterestOnEquity: 30_682, Dividends: 10_554, ValueAdded: true})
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

func TestEvaluateTheSixCriteriaAndWhatTheyRestOn(t *testing.T) {
	got := fundamentals.Evaluate(petrobras(), fundamentals.DefaultThresholds())
	dividends, incomes := 41_236.0, []float64{60_000, 70_000, 80_000, 90_000, 110_129}
	sum := 0.0
	for _, v := range incomes {
		sum += v
	}
	value := func(name string, got *float64, want float64) {
		t.Helper()
		if got == nil || math.Abs(*got-want) > 1e-6 {
			t.Errorf("%s = %v, want %v", name, got, want)
		}
	}
	value("trailing yield", got.TrailingYield, dividends/600_000)
	value("payout", got.Payout, dividends/110_129)
	value("payout of five years", got.Payout5y, 5*dividends/sum)
	value("P/L over five years", got.PriceEarnings5y, 600_000/(sum/5))
	value("P/VP", got.PriceToBook, 600_000.0/(417_587-1_801))
	if len(got.Flags) != 0 {
		t.Errorf("flags = %v", got.Flags)
	}
}

// One year of extraordinary dividends does not make a high yield: the
// criterion takes the average of five years, and the year is flagged.
func TestDividendYieldIsTheAverageOfFiveYears(t *testing.T) {
	in := petrobras()
	for i := range in.Flows {
		in.Flows[i].InterestOnEquity, in.Flows[i].Dividends = 0, 20_000
	}
	in.Flows[len(in.Flows)-1].Dividends = 120_000
	got := fundamentals.Evaluate(in, fundamentals.DefaultThresholds())
	approx(t, "dy", got.Metrics[fundamentals.DividendYield], (4*20_000.0+120_000)/5/600_000, fundamentals.Pass)
	if got.TrailingYield == nil || math.Abs(*got.TrailingYield-0.2) > 1e-9 {
		t.Errorf("trailing yield = %v", got.TrailingYield)
	}
	if !slices.Equal(got.Flags, []fundamentals.Flag{fundamentals.DividendMayNotRepeat}) {
		t.Errorf("flags = %v", got.Flags)
	}
	// Paying more than the profit cannot last either.
	in = petrobras()
	for i := range in.Flows {
		in.Flows[i].Dividends = in.Flows[i].ControllerIncome
	}
	if got := fundamentals.Evaluate(in, fundamentals.DefaultThresholds()); !slices.Contains(got.Flags, fundamentals.DividendMayNotRepeat) {
		t.Errorf("payout above the profit: flags = %v", got.Flags)
	}
}

// Under three years of statements of value added, the yield is of the last
// twelve months, flagged.
func TestAShortHistoryKeepsTheTrailingYield(t *testing.T) {
	in := petrobras()
	in.Flows = in.Flows[len(in.Flows)-2:]
	got := fundamentals.Evaluate(in, fundamentals.DefaultThresholds())
	approx(t, "dy", got.Metrics[fundamentals.DividendYield], 41_236.0/600_000, fundamentals.Pass)
	if !slices.Equal(got.Flags, []fundamentals.Flag{fundamentals.ShortHistory}) || got.PriceEarnings5y != nil {
		t.Errorf("flags = %v, P/L of five years = %v", got.Flags, got.PriceEarnings5y)
	}
}

// A profit far above the usual one, as a sale of assets, is flagged.
func TestAnUnusualProfitIsFlagged(t *testing.T) {
	in := petrobras()
	in.Flows[len(in.Flows)-1].ControllerIncome = 300_000
	got := fundamentals.Evaluate(in, fundamentals.DefaultThresholds())
	if !slices.Equal(got.Flags, []fundamentals.Flag{fundamentals.UnusualProfit}) {
		t.Errorf("flags = %v", got.Flags)
	}
}

func TestEvaluateFailsAndLeavesUnknownsOpen(t *testing.T) {
	in := petrobras()
	in.Flows[0].ControllerIncome = -10 // the base of the growth is a loss
	for i := range in.Flows {
		in.Flows[i].InterestOnEquity, in.Flows[i].Dividends = 0, 0
	}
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

// Cases from the audit of the real archives of 2025 and 2026.
func TestSharesFindTheUnitOfEachCount(t *testing.T) {
	year := func(income fundamentals.Money, eps float64) fundamentals.Flow {
		return fundamentals.Flow{Start: d(2025, 1, 1), End: d(2025, 12, 31), ControllerIncome: income, EPS: eps}
	}
	count := func(end time.Time, on, pn int64) fundamentals.Capital {
		return fundamentals.Capital{End: end, Ordinary: on, Preferred: pn}
	}
	ye, q1, q3 := d(2025, 12, 31), d(2026, 3, 31), d(2026, 9, 30)
	for name, tt := range map[string]struct {
		flows    []fundamentals.Flow
		capital  []fundamentals.Capital
		on, pn   int64
		verified bool
		jump     bool
	}{
		// A twelve months' profit far from the year's must not decide.
		"axia": {[]fundamentals.Flow{year(6_558_475_000, 2.29), {Start: d(2026, 1, 1), End: q3, ControllerIncome: 4_931_662_000}},
			[]fundamentals.Capital{count(ye, 2_372_787, 449_179)}, 2_372_787_000, 449_179_000, true, false},
		// A loss decides as well as a profit.
		"mrv": {[]fundamentals.Flow{year(-1_042_256_000, -1.85183)}, []fundamentals.Capital{count(ye, 562_835, 0)}, 562_835_000, 0, true, false},
		// A thousand times off is far outside any tolerance around one.
		"eneva": {[]fundamentals.Flow{year(2_000_000_000, 1.05)}, []fundamentals.Capital{count(ye, 3_165_000, 0)}, 3_165_000_000, 0, true, false},
		// A count that agrees with neither unit is returned as filed, not verified.
		"far": {[]fundamentals.Flow{year(2_000_000_000, 1.05)}, []fundamentals.Capital{count(ye, 3_165, 0)}, 3_165, 0, false, false},
		"units": {[]fundamentals.Flow{year(110_129_000_000, 8.54)}, []fundamentals.Capital{count(ye, 7_442_231_382, 5_446_501_379)},
			7_442_231_382, 5_446_501_379, true, false},
		// The unit changes between filings: thousands at the year end, units later.
		"orizon": {[]fundamentals.Flow{year(96_000_000, 1)}, []fundamentals.Capital{count(ye, 96_127, 0), count(q1, 137_324, 0), count(q3, 137_400_000, 0)},
			137_400_000, 0, true, false},
		// And the other way.
		"randon": {[]fundamentals.Flow{year(330_000_000, 1)}, []fundamentals.Capital{count(ye, 330_000_000, 0), count(q3, 330_000, 0)},
			330_000_000, 0, true, false},
		// A reverse split since the year end is told, but not undone.
		"toky": {[]fundamentals.Flow{year(-216_786_000, -1)}, []fundamentals.Capital{count(ye, 216_786_000, 0), count(q3, 2_709_000, 0)},
			2_709_000, 0, true, true},
		// Profit and EPS of opposite signs, or a count of another date, decide nothing.
		"signs": {[]fundamentals.Flow{year(1_000, -1)}, []fundamentals.Capital{count(ye, 1, 0)}, 1, 0, false, false},
		"none":  {nil, []fundamentals.Capital{count(ye, 100, 0)}, 100, 0, false, false},
		// An earlier year decides when the last one cannot.
		"earlier": {[]fundamentals.Flow{{Start: d(2024, 1, 1), End: d(2024, 12, 31), ControllerIncome: 50_000, EPS: 0.5}, year(70_000, 0)},
			[]fundamentals.Capital{count(d(2024, 12, 31), 100, 0), count(ye, 100, 0)}, 100_000, 0, true, false},
	} {
		got := fundamentals.SharesFrom(tt.flows, tt.capital)
		if got.Ordinary != tt.on || got.Preferred != tt.pn || got.Verified != tt.verified || got.Jump != tt.jump {
			t.Errorf("%s: %+v, want %d %d verified %v jump %v", name, got, tt.on, tt.pn, tt.verified, tt.jump)
		}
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

func TestSplitsSinceTheCountScaleIt(t *testing.T) {
	count := fundamentals.ShareCount{End: d(2026, 9, 30), Ordinary: 1000, Preferred: 500, Verified: true}
	gap := func(day time.Time, before, after float64) fundamentals.PriceGap {
		return fundamentals.PriceGap{Date: day, Before: before, After: after}
	}
	// A split of 2 for 1 of the ON in November, a grouping of 10 for 1 of the PN
	// in December, and an older gap that the count already holds.
	got := count.After(
		[]fundamentals.PriceGap{gap(d(2026, 9, 1), 30, 10), gap(d(2026, 11, 3), 40, 19.6)},
		[]fundamentals.PriceGap{gap(d(2026, 12, 1), 3, 31)})
	if got.Ordinary != 2000 || got.Preferred != 50 || !got.Verified || !got.Split {
		t.Errorf("after splits = %+v", got)
	}
	// A gap of no usual ratio cannot be followed.
	if got := count.After([]fundamentals.PriceGap{gap(d(2026, 11, 3), 40, 24)}, nil); got.Verified {
		t.Errorf("odd gap = %+v", got)
	}
	if got := count.After(nil, nil); got != count {
		t.Errorf("no gap = %+v", got)
	}
}

func TestSplitRatioRoundsToUsualRatios(t *testing.T) {
	for _, tt := range []struct {
		before, after, want float64
		ok                  bool
	}{
		{40, 19.6, 2, true},   // a dividend on the day moves the gap a little
		{3, 31, 0.1, true},    // grouping of 10 for 1
		{0.5, 49, 0.01, true}, // grouping of 100 for 1
		{12, 10, 1.2, true},   // bonus of 20%
		{30, 20.3, 1.5, true}, // 3 for 2
		{40, 24, 0, false},    // 1.67 is no usual ratio
	} {
		got, ok := fundamentals.SplitRatio(tt.before, tt.after)
		if ok != tt.ok || ok && math.Abs(got-tt.want) > 1e-9 {
			t.Errorf("%v → %v: %v %v, want %v %v", tt.before, tt.after, got, ok, tt.want, tt.ok)
		}
	}
}

// A company that does not consolidate files individual statements only. One
// basis is used per company, never a mix.
func TestOneBasisPerCompany(t *testing.T) {
	year := func(b fundamentals.Basis, y int) fundamentals.Flow {
		return fundamentals.Flow{Basis: b, Start: d(y, 1, 1), End: d(y, 12, 31), Revenue: 1}
	}
	quarter := fundamentals.Flow{Basis: fundamentals.Consolidated, Start: d(2026, 1, 1), End: d(2026, 3, 31), Revenue: 1}
	balances := []fundamentals.Balance{{Basis: fundamentals.Consolidated, End: d(2026, 3, 31)}, {Basis: fundamentals.Individual, End: d(2025, 12, 31)}}
	// A consolidated quarter without a consolidated year (DÖHLER): individual.
	flows, kept, basis := fundamentals.OneBasis([]fundamentals.Flow{year(fundamentals.Individual, 2025), quarter}, balances)
	if basis != fundamentals.Individual || len(flows) != 1 || len(kept) != 1 || kept[0].Basis != fundamentals.Individual {
		t.Errorf("individual = %v %+v %+v", basis, flows, kept)
	}
	flows, kept, basis = fundamentals.OneBasis([]fundamentals.Flow{year(fundamentals.Individual, 2025), year(fundamentals.Consolidated, 2025), quarter}, balances)
	if basis != fundamentals.Consolidated || len(flows) != 2 || len(kept) != 1 || kept[0].Basis != fundamentals.Consolidated {
		t.Errorf("consolidated = %v %+v %+v", basis, flows, kept)
	}
}

func TestRankLeavesOutIgnoredCriteria(t *testing.T) {
	value := func(v float64) fundamentals.Metric { return fundamentals.Metric{Value: &v} }
	rows := []fundamentals.Evaluation{
		{Metrics: map[fundamentals.Criterion]fundamentals.Metric{fundamentals.DividendYield: value(0.10), fundamentals.ReturnOnEquity: value(0.10)}},
		{Metrics: map[fundamentals.Criterion]fundamentals.Metric{fundamentals.DividendYield: value(0.05), fundamentals.ReturnOnEquity: value(0.20)}},
	}
	// Without the yield only the return on equity counts, so the second wins;
	// the three criteria missing from both add two each.
	got := fundamentals.Rank(rows, fundamentals.DividendYield)
	if got[0] != 2+6 || got[1] != 1+6 {
		t.Errorf("rank = %v", got)
	}
}

// Ignoring a criterion takes it out of the score; requiring one keeps the
// companies that pass it, or to which it does not apply.
func TestCriteriaCanBeRequiredOrIgnored(t *testing.T) {
	e := fundamentals.Evaluation{Metrics: map[fundamentals.Criterion]fundamentals.Metric{
		fundamentals.DividendYield:   {Status: fundamentals.Fail},
		fundamentals.PriceEarnings:   {Status: fundamentals.Pass},
		fundamentals.ReturnOnEquity:  {Status: fundamentals.Unknown},
		fundamentals.NetMargin:       {Status: fundamentals.NotApplicable},
		fundamentals.NetDebtToEBITDA: {Status: fundamentals.Pass},
		fundamentals.ProfitGrowth:    {Status: fundamentals.Pass},
	}, Score: 3, Applicable: 5}
	got := e.Without(fundamentals.DividendYield)
	if got.Score != 3 || got.Applicable != 4 || got.Metrics[fundamentals.DividendYield].Status != fundamentals.Fail {
		t.Errorf("without the yield: %+v", got)
	}
	if e.Score != 3 || e.Applicable != 5 {
		t.Error("the evaluation given was changed")
	}
	for name, tc := range map[string]struct {
		required []fundamentals.Criterion
		meets    bool
		unknown  bool
	}{
		"none":           {nil, true, false},
		"passed":         {[]fundamentals.Criterion{fundamentals.PriceEarnings}, true, false},
		"not applicable": {[]fundamentals.Criterion{fundamentals.NetMargin}, true, false},
		"failed":         {[]fundamentals.Criterion{fundamentals.PriceEarnings, fundamentals.DividendYield}, false, false},
		"unknown":        {[]fundamentals.Criterion{fundamentals.ReturnOnEquity}, false, true},
		"failed first":   {[]fundamentals.Criterion{fundamentals.DividendYield, fundamentals.ReturnOnEquity}, false, false},
	} {
		if meets, unknown := e.Meets(tc.required); meets != tc.meets || unknown != tc.unknown {
			t.Errorf("%s: meets %v, unknown %v", name, meets, unknown)
		}
	}
}

func TestTiersCountTheMissedCriteria(t *testing.T) {
	for _, tc := range []struct {
		score, applicable int
		want              fundamentals.Tier
	}{
		{6, 6, fundamentals.Top}, {5, 6, fundamentals.Decent}, {4, 6, fundamentals.Decent}, {3, 6, fundamentals.Avoid},
		{4, 4, fundamentals.Top}, {0, 0, fundamentals.Avoid},
	} {
		if got := (fundamentals.Evaluation{Score: tc.score, Applicable: tc.applicable}).Tier(); got != tc.want {
			t.Errorf("%d of %d: %s, want %s", tc.score, tc.applicable, got, tc.want)
		}
	}
	if !fundamentals.Top.AtLeast(fundamentals.Decent) || fundamentals.Avoid.AtLeast(fundamentals.Decent) || !fundamentals.Decent.AtLeast(fundamentals.Decent) {
		t.Error("tiers out of order")
	}
}
