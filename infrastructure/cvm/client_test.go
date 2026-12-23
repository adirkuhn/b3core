package cvm

import (
	"archive/zip"
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	appfundamentals "github.com/adirkuhn/b3core/application/fundamentals"
	"github.com/adirkuhn/b3core/domain/fundamentals"
)

func TestClientDownloadsArchives(t *testing.T) {
	var body bytes.Buffer
	w := zip.NewWriter(&body)
	f, _ := w.Create("dfp_cia_aberta_composicao_capital_2025.csv")
	_, _ = f.Write([]byte(capitalHeader + "11.111.111/0001-11;2025-12-31;1;OLEO S.A.;10;20;30;1;2;3\n"))
	_ = w.Close()
	server := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/dados/CIA_ABERTA/DOC/DFP/DADOS/dfp_cia_aberta_2025.zip" {
			http.NotFound(rw, r)
			return
		}
		rw.Header().Set("Last-Modified", "Sun, 20 Dec 2026 06:00:00 GMT")
		_, _ = rw.Write(body.Bytes())
	}))
	defer server.Close()
	c := NewClient(server.URL)
	dfp := appfundamentals.Archive{Document: appfundamentals.Yearly, Year: 2025}
	if stamp, err := c.Stamp(t.Context(), dfp); err != nil || stamp == "" {
		t.Errorf("stamp = %q, %v", stamp, err)
	}
	got, err := c.Statements(t.Context(), dfp)
	if err != nil || len(got.Capital) != 1 || got.Capital[0].Value.Preferred != 20 {
		t.Fatalf("statements = %+v, %v", got, err)
	}
	missing := appfundamentals.Archive{Document: appfundamentals.Quarterly, Year: 2027}
	if _, err := c.Stamp(t.Context(), missing); !errors.Is(err, fundamentals.ErrNotPublished) {
		t.Errorf("missing stamp: %v", err)
	}
	if _, err := c.Statements(t.Context(), missing); !errors.Is(err, fundamentals.ErrNotPublished) {
		t.Errorf("missing archive: %v", err)
	}
}
