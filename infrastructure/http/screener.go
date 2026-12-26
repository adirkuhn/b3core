package httpapi

import (
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	appfundamentals "github.com/adirkuhn/b3core/application/fundamentals"
	"github.com/adirkuhn/b3core/domain/fundamentals"
)

const maxSector = 200

type criterionView struct {
	Status string   `json:"status"`
	Value  *float64 `json:"value,omitempty"`
}

type fundamentalsEvaluationView struct {
	Score      int                      `json:"score"`
	Applicable int                      `json:"applicable"`
	MarketCap  *float64                 `json:"market_cap,omitempty"`
	AsOf       *string                  `json:"as_of,omitempty"`
	Criteria   map[string]criterionView `json:"criteria"`
	// What the yield and the P/L rest on, and warnings of numbers that may
	// not repeat.
	TrailingYield   *float64 `json:"trailing_yield,omitempty"`
	Payout          *float64 `json:"payout,omitempty"`
	Payout5y        *float64 `json:"payout_5y,omitempty"`
	PriceEarnings5y *float64 `json:"price_earnings_5y,omitempty"`
	PriceToBook     *float64 `json:"price_to_book,omitempty"`
	Flags           []string `json:"flags"`
}

func viewEvaluation(e fundamentals.Evaluation) fundamentalsEvaluationView {
	v := fundamentalsEvaluationView{Score: e.Score, Applicable: e.Applicable, MarketCap: finite(e.MarketCap), Criteria: map[string]criterionView{},
		TrailingYield: finite(e.TrailingYield), Payout: finite(e.Payout), Payout5y: finite(e.Payout5y),
		PriceEarnings5y: finite(e.PriceEarnings5y), PriceToBook: finite(e.PriceToBook), Flags: []string{}}
	for _, f := range e.Flags {
		v.Flags = append(v.Flags, string(f))
	}
	if !e.AsOf.IsZero() {
		v.AsOf = new(formatDate(e.AsOf))
	}
	for _, c := range fundamentals.Criteria() {
		m := e.Metrics[c]
		v.Criteria[string(c)] = criterionView{Status: string(m.Status), Value: finite(m.Value)}
	}
	return v
}

// finite drops values that JSON cannot carry.
func finite(v *float64) *float64 {
	if v == nil || math.IsNaN(*v) || math.IsInf(*v, 0) {
		return nil
	}
	return v
}

type thresholdsView struct {
	MinLiquidity      float64 `json:"min_liquidity"`
	LiquiditySessions int     `json:"liquidity_sessions"`
	MinDividendYield  float64 `json:"min_dividend_yield"`
	MinPriceEarnings  float64 `json:"min_price_earnings"`
	MaxPriceEarnings  float64 `json:"max_price_earnings"`
	MinROE            float64 `json:"min_return_on_equity"`
	MinNetMargin      float64 `json:"min_net_margin"`
	MaxNetDebt        float64 `json:"max_net_debt_to_ebitda"`
	MinGrowth         float64 `json:"min_profit_growth"`
	GrowthYears       int     `json:"growth_years"`
}

func viewThresholds(th fundamentals.Thresholds, minLiquidity float64, sessions int) thresholdsView {
	return thresholdsView{MinLiquidity: minLiquidity, LiquiditySessions: sessions, MinDividendYield: th.MinDividendYield,
		MinPriceEarnings: th.MinPriceEarnings, MaxPriceEarnings: th.MaxPriceEarnings, MinROE: th.MinROE, MinNetMargin: th.MinNetMargin,
		MaxNetDebt: th.MaxNetDebt, MinGrowth: th.MinGrowth, GrowthYears: th.GrowthYears}
}

type screenerCompanyView struct {
	CNPJ   string `json:"cnpj"`
	Name   string `json:"name"`
	Sector string `json:"sector"`
}

type screenerRowView struct {
	Position   int                        `json:"position"`
	Rank       int                        `json:"rank"`
	Ticker     string                     `json:"ticker"`
	Class      string                     `json:"class"`
	Company    screenerCompanyView        `json:"company"`
	Close      float64                    `json:"close"`
	CloseDay   string                     `json:"close_day"`
	Liquidity  float64                    `json:"liquidity"`
	Evaluation fundamentalsEvaluationView `json:"evaluation"`
	Closes     []float64                  `json:"closes,omitempty"`
	Change     *float64                   `json:"change,omitempty"`
}

type screenerPageView struct {
	Items      []screenerRowView `json:"items"`
	NextCursor string            `json:"next_cursor,omitempty"`
	Total      int               `json:"total"`
	Sectors    []string          `json:"sectors"`
	Thresholds thresholdsView    `json:"thresholds"`
	Defaults   thresholdsView    `json:"defaults"`
	// UnknownLeftOut counts the shares whose data did not decide a required criterion.
	UnknownLeftOut int `json:"unknown_left_out"`
}

// tiersByScore maps the min_score parameter to the lowest tier kept.
var tiersByScore = map[string]fundamentals.Tier{"fair": fundamentals.Decent, "good": fundamentals.Top}

// queryCriteria reads a comma-separated list of criteria, each once.
func queryCriteria(c *gin.Context, name string) ([]fundamentals.Criterion, bool) {
	text := c.Query(name)
	if text == "" {
		return nil, true
	}
	var out []fundamentals.Criterion
	for part := range strings.SplitSeq(text, ",") {
		criterion := fundamentals.Criterion(part)
		if !slices.Contains(fundamentals.Criteria(), criterion) || slices.Contains(out, criterion) {
			invalidParameter(c, name)
			return nil, false
		}
		out = append(out, criterion)
	}
	return out, true
}

// screenModes reads which criteria are required or ignored, the lowest
// score and the order.
func screenModes(c *gin.Context, input *appfundamentals.ScreenInput) bool {
	var ok bool
	if input.Require, ok = queryCriteria(c, "require"); !ok {
		return false
	}
	if input.Ignore, ok = queryCriteria(c, "ignore"); !ok {
		return false
	}
	for _, r := range input.Require {
		if slices.Contains(input.Ignore, r) {
			invalidParameter(c, "ignore")
			return false
		}
	}
	if score := c.Query("min_score"); score != "" {
		if input.MinTier, ok = tiersByScore[score]; !ok {
			invalidParameter(c, "min_score")
			return false
		}
	}
	input.Sort = appfundamentals.Sort(c.Query("sort"))
	if input.Sort != "" && !input.Sort.Valid() {
		invalidParameter(c, "sort")
		return false
	}
	return true
}

// queryNumber reads an optional number within bounds.
func queryNumber(c *gin.Context, name string, low, high float64) (*float64, bool) {
	text := c.Query(name)
	if text == "" {
		return nil, true
	}
	v, err := strconv.ParseFloat(text, 64)
	if err != nil || math.IsNaN(v) || v < low || v > high {
		invalidParameter(c, name)
		return nil, false
	}
	return &v, true
}

func (d API) screenShares(c *gin.Context) {
	input := appfundamentals.ScreenInput{User: userOf(c), Sector: c.Query("sector")}
	if len(input.Sector) > maxSector {
		invalidParameter(c, "sector")
		return
	}
	o := &input.Overrides
	for _, p := range []struct {
		name      string
		low, high float64
		target    **float64
	}{
		{"min_liquidity", 0, 1e10, &input.MinLiquidity},
		{"min_dividend_yield", 0, 0.5, &o.MinDividendYield},
		{"min_price_earnings", 0, 100, &o.MinPriceEarnings},
		{"max_price_earnings", 1, 200, &o.MaxPriceEarnings},
		{"min_return_on_equity", 0, 1, &o.MinROE},
		{"min_net_margin", 0, 1, &o.MinNetMargin},
		{"max_net_debt_to_ebitda", 0, 20, &o.MaxNetDebt},
		{"min_profit_growth", -1, 1, &o.MinGrowth},
	} {
		v, ok := queryNumber(c, p.name, p.low, p.high)
		if !ok {
			return
		}
		*p.target = v
	}
	if !screenModes(c, &input) {
		return
	}
	limit, ok := pageSize(c)
	if !ok {
		return
	}
	offset := 0
	if cursor := c.Query("cursor"); cursor != "" {
		n, err := strconv.Atoi(cursor)
		if err != nil || n < 0 || n > 1_000_000 {
			invalidParameter(c, "cursor")
			return
		}
		offset = n
	}
	screened, err := d.Screener.Execute(c.Request.Context(), input)
	if err != nil {
		d.fail(c, err)
		return
	}
	page := screened.Rows[min(offset, len(screened.Rows)):min(offset+limit, len(screened.Rows))]
	view := screenerPageView{Items: mapped(page, viewScreenerRow), Total: len(screened.Rows), Sectors: screened.Sectors,
		Thresholds:     viewThresholds(screened.Thresholds, screened.MinLiquidity, screened.Sessions),
		Defaults:       viewThresholds(screened.Defaults, screened.DefaultLiquidity, screened.Sessions),
		UnknownLeftOut: screened.UnknownLeftOut}
	if view.Sectors == nil {
		view.Sectors = []string{}
	}
	if offset+limit < len(screened.Rows) {
		view.NextCursor = strconv.Itoa(offset + limit)
	}
	c.JSON(http.StatusOK, view)
}

func viewScreenerRow(r appfundamentals.Row) screenerRowView {
	return screenerRowView{Position: r.Position, Rank: r.Rank, Ticker: r.Ticker, Class: string(r.Class),
		Company: screenerCompanyView{CNPJ: r.Company.CNPJ, Name: r.Company.Name, Sector: r.Company.Sector},
		Close:   r.Quote.Close, CloseDay: formatDate(r.Quote.Day), Liquidity: r.Quote.Liquidity, Evaluation: viewEvaluation(r.Evaluation),
		Closes: r.Closes, Change: finite(r.Change)}
}

type periodView struct {
	Start            string   `json:"start"`
	End              string   `json:"end"`
	Revenue          float64  `json:"revenue"`
	EBIT             float64  `json:"ebit"`
	NetIncome        float64  `json:"net_income"`
	ControllerIncome float64  `json:"controller_income"`
	DandA            *float64 `json:"d_and_a,omitempty"`
	InterestOnEquity *float64 `json:"interest_on_equity,omitempty"`
	Dividends        *float64 `json:"dividends,omitempty"`
	EPS              *float64 `json:"eps,omitempty"`
}

func viewPeriod(f fundamentals.Flow) periodView {
	v := periodView{Start: formatDate(f.Start), End: formatDate(f.End), Revenue: float64(f.Revenue), EBIT: float64(f.EBIT),
		NetIncome: float64(f.NetIncome), ControllerIncome: float64(f.ControllerIncome)}
	// Without the statement of value added these figures are unknown, not zero.
	if f.ValueAdded {
		v.DandA, v.InterestOnEquity, v.Dividends = new(float64(f.DandA)), new(float64(f.InterestOnEquity)), new(float64(f.Dividends))
	}
	if f.EPS != 0 {
		v.EPS = finite(new(f.EPS))
	}
	return v
}

type fundamentalsTickerView struct {
	Ticker    string   `json:"ticker"`
	Class     string   `json:"class"`
	Close     *float64 `json:"close,omitempty"`
	CloseDay  *string  `json:"close_day,omitempty"`
	Liquidity *float64 `json:"liquidity,omitempty"`
}

type fundamentalsCompanyView struct {
	CNPJ     string `json:"cnpj"`
	CVMCode  string `json:"cvm_code"`
	Name     string `json:"name"`
	Sector   string `json:"sector"`
	Activity string `json:"activity"`
	// Financial companies file another chart: margin, cash and debt do not apply.
	Financial bool `json:"financial"`
	// Basis of the statements: individual for companies without subsidiaries.
	Basis string `json:"basis"`
}

type balanceView struct {
	End         string  `json:"end"`
	Cash        float64 `json:"cash"`
	Investments float64 `json:"investments"`
	ShortDebt   float64 `json:"short_debt"`
	LongDebt    float64 `json:"long_debt"`
	Equity      float64 `json:"equity"`
	Minority    float64 `json:"minority"`
}

type sharesView struct {
	End       string `json:"end"`
	Ordinary  int64  `json:"ordinary"`
	Preferred int64  `json:"preferred"`
	Verified  bool   `json:"verified"`
	Split     bool   `json:"split"`
	Jump      bool   `json:"jump"`
}

type fundamentalsView struct {
	Company     fundamentalsCompanyView    `json:"company"`
	Tickers     []fundamentalsTickerView   `json:"tickers"`
	Evaluation  fundamentalsEvaluationView `json:"evaluation"`
	Trailing    *periodView                `json:"trailing,omitempty"`
	Periods     []periodView               `json:"periods"`
	Balance     *balanceView               `json:"balance,omitempty"`
	Shares      *sharesView                `json:"shares,omitempty"`
	Thresholds  thresholdsView             `json:"thresholds"`
	NextRelease *string                    `json:"next_release,omitempty"`
}

// maxPeriods bounds the periods of a response: the yearly and quarterly
// filings since 2009, with room to spare.
const maxPeriods = 500

func (d API) getFundamentals(c *gin.Context) {
	ticker, ok := pathTicker(c)
	if !ok {
		return
	}
	detail, err := d.Screener.Company(c.Request.Context(), userOf(c), ticker)
	if err != nil {
		d.fail(c, err)
		return
	}
	co := detail.Company
	view := fundamentalsView{Company: fundamentalsCompanyView{CNPJ: co.CNPJ, CVMCode: co.CVMCode, Name: co.Name, Sector: co.Sector, Activity: co.Activity,
		Financial: co.Financial(), Basis: string(detail.Basis)},
		Tickers: []fundamentalsTickerView{}, Evaluation: viewEvaluation(detail.Evaluation),
		Thresholds: viewThresholds(detail.Thresholds, 0, 0)}
	view.Thresholds.MinLiquidity, view.Thresholds.LiquiditySessions = 0, 1
	if detail.NextRelease != nil {
		view.NextRelease = new(formatDate(*detail.NextRelease))
	}
	for _, l := range co.Listings {
		t := fundamentalsTickerView{Ticker: l.Ticker, Class: string(l.Class)}
		if q, ok := detail.Quotes[l.Ticker]; ok {
			t.Close, t.CloseDay, t.Liquidity = new(q.Close), new(formatDate(q.Day)), new(q.Liquidity)
		}
		view.Tickers = append(view.Tickers, t)
	}
	if ttm, ok := fundamentals.Trailing(detail.Flows); ok {
		view.Trailing = new(viewPeriod(ttm))
	}
	periods := slices.Clone(detail.Flows)
	slices.SortFunc(periods, func(a, b fundamentals.Flow) int {
		if c := b.End.Compare(a.End); c != 0 {
			return c
		}
		return a.Start.Compare(b.Start)
	})
	view.Periods = mapped(periods[:min(len(periods), maxPeriods)], viewPeriod)
	if b := detail.Balance; b != nil {
		view.Balance = &balanceView{End: formatDate(b.End), Cash: float64(b.Cash), Investments: float64(b.Investments),
			ShortDebt: float64(b.ShortDebt), LongDebt: float64(b.LongDebt), Equity: float64(b.Equity), Minority: float64(b.Minority)}
	}
	if k := detail.Shares; !k.End.IsZero() {
		view.Shares = &sharesView{End: formatDate(k.End), Ordinary: max(k.Ordinary, 0), Preferred: max(k.Preferred, 0),
			Verified: k.Verified, Split: k.Split, Jump: k.Jump}
	}
	c.JSON(http.StatusOK, view)
}
