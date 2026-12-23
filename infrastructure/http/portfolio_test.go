package httpapi_test

import (
	"bytes"
	"context"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	validator "github.com/pb33f/libopenapi-validator"

	appportfolio "github.com/adirkuhn/b3core/application/portfolio"
	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/identity"
	"github.com/adirkuhn/b3core/domain/portfolio"
)

type (
	fakePortfolio    struct{ *fakes }
	fakeImport       struct{ *fakes }
	fakeDeleteImport struct{ *fakes }
)

func sampleImport() portfolio.Import {
	day := calendar.Date(2026, 1, 5)
	return portfolio.Import{ID: uuid.MustParse(entityID), Kind: portfolio.Trades, FileName: "negociacao.xlsx", Hash: strings.Repeat("a", 64),
		Rows: 3, Added: 2, Skipped: 1, FirstDay: &day, LastDay: &day, CreatedAt: time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)}
}

func (f fakePortfolio) Consolidated(context.Context, identity.Identity) ([]appportfolio.Holding, error) {
	held := appportfolio.Holding{Position: portfolio.Position{Ticker: "ABCD4", Quantity: 100, Cost: 10_000_000, Average: 100_000,
		FirstBuy: calendar.Date(2026, 1, 5), Realised: -50_000, Income: 25_000},
		Last: &appportfolio.Close{Price: 120_000, Day: calendar.Date(2026, 12, 22)}}
	sold := appportfolio.Holding{Position: portfolio.Position{Ticker: "WXYZ3", Realised: 10_000, Incomplete: true}}
	return []appportfolio.Holding{held, sold}, f.err
}

func (f fakePortfolio) Imports(context.Context, identity.Identity, portfolio.Filter) ([]portfolio.Import, error) {
	return []portfolio.Import{sampleImport()}, f.err
}

func (f fakePortfolio) Movements(_ context.Context, _ identity.Identity, ticker string, _ portfolio.Filter) ([]portfolio.Stored, error) {
	return []portfolio.Stored{{ID: uuid.New(), ImportID: uuid.MustParse(entityID), Movement: portfolio.Movement{Date: calendar.Date(2026, 1, 5),
		Ticker: ticker, Kind: portfolio.Dividend, Value: 25_000}}}, f.err
}

func (f fakeImport) Execute(_ context.Context, in appportfolio.ImportInput) (appportfolio.Imported, error) {
	f.imported = in
	return appportfolio.Imported{Import: sampleImport(), SkippedRows: []portfolio.Skipped{{Row: 4, Reason: portfolio.Unhandled, Detail: "Leilão"}}}, f.err
}

func (f fakeDeleteImport) Execute(context.Context, appportfolio.DeleteImportInput) error {
	return f.err
}

// upload builds a multipart request with the parts.
func upload(t *testing.T, parts map[string]string, content []byte) *http.Request {
	t.Helper()
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	for name, file := range parts {
		part, err := w.CreateFormFile(name, file)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write(content); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("POST", "http://localhost:8080/api/v1/portfolio/imports", &body)
	r.Header.Set("Content-Type", w.FormDataContentType())
	return withSession(r)
}

func TestPortfolioResponsesMatchTheContract(t *testing.T) {
	v, errs := validator.NewValidator(contract(t))
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	file := map[string]string{"file": "negociacao.xlsx"}
	for name, tt := range map[string]struct {
		request func() *http.Request
		err     error
		status  int
		code    string
	}{
		"portfolio":  {func() *http.Request { return withSession(jsonRequest("GET", "/api/v1/portfolio", "")) }, nil, 200, ""},
		"imports":    {func() *http.Request { return withSession(jsonRequest("GET", "/api/v1/portfolio/imports?limit=1", "")) }, nil, 200, ""},
		"bad cursor": {func() *http.Request { return withSession(jsonRequest("GET", "/api/v1/portfolio/imports?cursor=x", "")) }, nil, 400, "INVALID_PARAMETER"},
		"movements":  {func() *http.Request { return withSession(jsonRequest("GET", "/api/v1/portfolio/ABCD4/movements", "")) }, nil, 200, ""},
		"bad ticker": {func() *http.Request { return withSession(jsonRequest("GET", "/api/v1/portfolio/abcd/movements", "")) }, nil, 400, "INVALID_PARAMETER"},
		"delete": {func() *http.Request {
			return withSession(jsonRequest("DELETE", "/api/v1/portfolio/imports/"+entityID, ""))
		}, nil, 204, ""},
		"delete missing": {func() *http.Request {
			return withSession(jsonRequest("DELETE", "/api/v1/portfolio/imports/"+entityID, ""))
		}, portfolio.ErrNotFound, 404, "NOT_FOUND"},
		"import":          {func() *http.Request { return upload(t, file, []byte("xlsx")) }, nil, 201, ""},
		"unknown file":    {func() *http.Request { return upload(t, file, []byte("xlsx")) }, portfolio.ErrUnknownFile, 400, "UNKNOWN_FILE"},
		"expands":         {func() *http.Request { return upload(t, file, []byte("xlsx")) }, portfolio.ErrFileTooBig, 413, "FILE_TOO_BIG"},
		"imported before": {func() *http.Request { return upload(t, file, []byte("xlsx")) }, portfolio.ErrDuplicateFile, 409, "ALREADY_IMPORTED"},
		"too many":        {func() *http.Request { return upload(t, file, []byte("xlsx")) }, portfolio.ErrTooManyImports, 409, "TOO_MANY_IMPORTS"},
		"no file":         {func() *http.Request { return upload(t, map[string]string{}, nil) }, nil, 400, "VALIDATION_FAILED"},
		"other part":      {func() *http.Request { return upload(t, map[string]string{"photo": "x.png"}, []byte("x")) }, nil, 400, "VALIDATION_FAILED"},
		"two files": {func() *http.Request {
			return upload(t, map[string]string{"file": "a.xlsx", "file2": "b.xlsx"}, []byte("x"))
		}, nil, 400, "VALIDATION_FAILED"},
		"not multipart": {func() *http.Request { return withSession(jsonRequest("POST", "/api/v1/portfolio/imports", `{}`)) }, nil, 400, "VALIDATION_FAILED"},
		"too big":       {func() *http.Request { return upload(t, file, bytes.Repeat([]byte("x"), 5<<20)) }, nil, 413, "FILE_TOO_BIG"},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFakes()
			f.err = tt.err
			r, w := tt.request(), httptest.NewRecorder()
			f.api(t).ServeHTTP(w, r)
			if w.Code != tt.status || tt.code != "" && !strings.Contains(w.Body.String(), `"code":"`+tt.code+`"`) {
				t.Fatalf("got %d %s, want %d %s", w.Code, w.Body, tt.status, tt.code)
			}
			if ok, problems := v.ValidateHttpResponse(r, w.Result()); !ok {
				for _, p := range problems {
					t.Errorf("%s: %s", p.Message, p.Reason)
				}
			}
		})
	}
}

func TestImportTakesTheUserFromTheSession(t *testing.T) {
	f := newFakes()
	w := httptest.NewRecorder()
	f.api(t).ServeHTTP(w, upload(t, map[string]string{"file": "../../etc/negociação.xlsx"}, []byte("xlsx")))
	if w.Code != 201 {
		t.Fatalf("got %d %s", w.Code, w.Body)
	}
	if f.imported.User.UserID != f.user.UserID || string(f.imported.Content) != "xlsx" || f.imported.FileName != "negociação.xlsx" {
		t.Errorf("input = %+v", f.imported)
	}
	if strings.Contains(w.Body.String(), "hash") {
		t.Errorf("response shows the hash: %s", w.Body)
	}
}
