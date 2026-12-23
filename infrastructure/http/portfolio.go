package httpapi

import (
	"errors"
	"io"
	"mime"
	"net/http"
	"path"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	appportfolio "github.com/adirkuhn/b3core/application/portfolio"
	"github.com/adirkuhn/b3core/domain/portfolio"
)

const (
	// maxPortfolioFile is far above the exports of a person.
	maxPortfolioFile = 4 << 20
	// importLimit bounds the imports of a user in a minute: each is parsed.
	importLimit = 10
	// maxSkippedRows bounds the rows left out that a response lists.
	maxSkippedRows = 200
	maxFileName    = 255
)

type portfolioImportView struct {
	ID        uuid.UUID `json:"id"`
	URI       string    `json:"uri"`
	Kind      string    `json:"kind"`
	FileName  string    `json:"file_name"`
	Rows      int       `json:"rows"`
	Added     int       `json:"added"`
	Skipped   int       `json:"skipped"`
	FirstDay  *string   `json:"first_day,omitempty"`
	LastDay   *string   `json:"last_day,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

func viewImport(i portfolio.Import) portfolioImportView {
	return portfolioImportView{ID: i.ID, URI: i.URI(), Kind: string(i.Kind), FileName: i.FileName, Rows: i.Rows, Added: i.Added,
		Skipped: i.Skipped, FirstDay: optionalDate(i.FirstDay), LastDay: optionalDate(i.LastDay), CreatedAt: i.CreatedAt}
}

func optionalDate(d *time.Time) *string {
	if d == nil {
		return nil
	}
	return new(formatDate(*d))
}

type skippedRowView struct {
	Row    int    `json:"row"`
	Reason string `json:"reason"`
	Detail string `json:"detail,omitempty"`
}

type importResultView struct {
	Import      portfolioImportView `json:"import"`
	SkippedRows []skippedRowView    `json:"skipped_rows"`
}

type movementView struct {
	ID       uuid.UUID `json:"id"`
	ImportID uuid.UUID `json:"import_id"`
	Date     string    `json:"date"`
	Ticker   string    `json:"ticker"`
	Kind     string    `json:"kind"`
	Quantity int64     `json:"quantity"`
	Price    float64   `json:"price"`
	Value    float64   `json:"value"`
}

func viewMovement(m portfolio.Stored) movementView {
	return movementView{ID: m.ID, ImportID: m.ImportID, Date: formatDate(m.Date), Ticker: m.Ticker, Kind: string(m.Kind),
		Quantity: m.Quantity, Price: m.Price.Reais(), Value: m.Value.Reais()}
}

type holdingView struct {
	Ticker      string   `json:"ticker"`
	Quantity    int64    `json:"quantity"`
	Cost        float64  `json:"cost"`
	Average     float64  `json:"average_price"`
	FirstBuy    *string  `json:"first_buy,omitempty"`
	Realised    float64  `json:"realised_profit"`
	Income      float64  `json:"income"`
	Incomplete  bool     `json:"incomplete"`
	LastPrice   *float64 `json:"last_price,omitempty"`
	LastDay     *string  `json:"last_day,omitempty"`
	MarketValue *float64 `json:"market_value,omitempty"`
	OpenProfit  *float64 `json:"open_profit,omitempty"`
}

func viewHolding(h appportfolio.Holding) holdingView {
	v := holdingView{Ticker: h.Ticker, Quantity: h.Quantity, Cost: h.Cost.Reais(), Average: h.Average.Reais(),
		Realised: h.Realised.Reais(), Income: h.Income.Reais(), Incomplete: h.Incomplete}
	if !h.FirstBuy.IsZero() {
		v.FirstBuy = new(formatDate(h.FirstBuy))
	}
	if open, ok := h.Open(); ok {
		v.LastPrice, v.LastDay = new(h.Last.Price.Reais()), new(formatDate(h.Last.Day))
		v.MarketValue, v.OpenProfit = new((h.Cost + open).Reais()), new(open.Reais())
	}
	return v
}

func (d API) getPortfolio(c *gin.Context) {
	held, err := d.Portfolio.Consolidated(c.Request.Context(), userOf(c))
	if err != nil {
		d.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"holdings": mapped(held, viewHolding)})
}

func (d API) listPortfolioImports(c *gin.Context) {
	before, limit, ok := idPage(c)
	if !ok {
		return
	}
	found, err := d.Portfolio.Imports(c.Request.Context(), userOf(c), portfolio.Filter{Before: before, Limit: limit + 1})
	if err != nil {
		d.fail(c, err)
		return
	}
	found, next := cutPage(found, limit, func(i portfolio.Import) uuid.UUID { return i.ID })
	c.JSON(http.StatusOK, list[portfolioImportView]{Items: mapped(found, viewImport), NextCursor: next})
}

func (d API) listPortfolioMovements(c *gin.Context) {
	ticker, ok := pathTicker(c)
	if !ok {
		return
	}
	before, limit, ok := idPage(c)
	if !ok {
		return
	}
	found, err := d.Portfolio.Movements(c.Request.Context(), userOf(c), ticker, portfolio.Filter{Before: before, Limit: limit + 1})
	if err != nil {
		d.fail(c, err)
		return
	}
	found, next := cutPage(found, limit, func(m portfolio.Stored) uuid.UUID { return m.ID })
	c.JSON(http.StatusOK, list[movementView]{Items: mapped(found, viewMovement), NextCursor: next})
}

func (d API) deletePortfolioImport(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	err := d.DeletePortfolioImport.Execute(c.Request.Context(), appportfolio.DeleteImportInput{User: userOf(c), ImportID: id, Origin: originOf(c)})
	if err != nil {
		d.fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (d API) importPortfolioFile(c *gin.Context) {
	if _, reset, ok := d.Limiter.Take("portfolio import of "+userOf(c).UserID.String(), importLimit); !ok {
		refuseBusy(c, reset)
		return
	}
	name, content, ok := readUpload(c)
	if !ok {
		return
	}
	imported, err := d.ImportPortfolio.Execute(c.Request.Context(),
		appportfolio.ImportInput{User: userOf(c), FileName: name, Content: content, Origin: originOf(c)})
	if err != nil {
		d.fail(c, err)
		return
	}
	rows := imported.SkippedRows[:min(len(imported.SkippedRows), maxSkippedRows)]
	c.JSON(http.StatusCreated, importResultView{Import: viewImport(imported.Import), SkippedRows: mapped(rows, func(s portfolio.Skipped) skippedRowView {
		return skippedRowView{Row: s.Row, Reason: string(s.Reason), Detail: s.Detail}
	})})
}

// readUpload reads the only part of a multipart body, a file named file,
// without writing it to disk.
func readUpload(c *gin.Context) (name string, content []byte, ok bool) {
	missing := func() {
		abort(c, http.StatusBadRequest, "VALIDATION_FAILED", fieldError{Field: "file", Code: "REQUIRED"})
	}
	tooBig := func() {
		abort(c, http.StatusRequestEntityTooLarge, "FILE_TOO_BIG", fieldError{Field: "file", Code: "INVALID_MAX"})
	}
	if media, _, err := mime.ParseMediaType(c.GetHeader("Content-Type")); err != nil || media != "multipart/form-data" {
		missing()
		return "", nil, false
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxPortfolioFile+64<<10)
	reader, err := c.Request.MultipartReader()
	if err != nil {
		missing()
		return "", nil, false
	}
	found := false
	for {
		part, err := reader.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			tooBig()
			return "", nil, false
		}
		if err != nil || found || part.FormName() != "file" {
			missing()
			return "", nil, false
		}
		content, err = io.ReadAll(io.LimitReader(part, maxPortfolioFile+1))
		if errors.As(err, &tooLarge) || len(content) > maxPortfolioFile {
			tooBig()
			return "", nil, false
		}
		if err != nil || len(content) == 0 {
			missing()
			return "", nil, false
		}
		name, found = cleanFileName(part.FileName()), true
	}
	if !found {
		missing()
		return "", nil, false
	}
	return name, content, true
}

// cleanFileName keeps the last element of the name, without control
// characters, at most maxFileName bytes long.
func cleanFileName(name string) string {
	name = path.Base(strings.ReplaceAll(name, `\`, "/"))
	name = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == utf8.RuneError {
			return -1
		}
		return r
	}, name))
	for len(name) > maxFileName {
		_, size := utf8.DecodeLastRuneInString(name)
		name = name[:len(name)-size]
	}
	if name == "" || name == "." || name == "/" {
		return "export.xlsx"
	}
	return name
}
