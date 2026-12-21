package b3_test

import (
	"archive/zip"
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/infrastructure/b3"
)

const tradeHeader = "DataReferencia;CodigoInstrumento;AcaoAtualizacao;PrecoNegocio;QuantidadeNegociada;HoraFechamento;CodigoIdentificadorNegocio;TipoSessaoPregao;DataNegocio;CodigoParticipanteComprador;CodigoParticipanteVendedor\n"

// Synthetic trades, not in the order of time.
const tradeRows = "2026-12-18;ABCD3;0;10,500;200;100200000;30;1;2026-12-18;1;2\n" +
	"2026-12-18;ABCD3;0;10,000;100;100001000;20;1;2026-12-18;1;2\n" +
	"2026-12-18;ABCD3;0;9,990;100;100001000;10;1;2026-12-18;1;2\n" +
	"2026-12-18;ABCD3;0;11,000;300;180600000;40;1;2026-12-18;1;2\n" +
	"2026-12-18;ABCD3;0;99,000;300;183500000;50;6;2026-12-18;1;2\n" + // after the close
	"2026-12-18;ABCD3;0;55,000;300;015300000;60;1;2026-12-17;1;2\n" + // of the day before
	"2026-12-18;ABCD3;2;77,000;300;110000000;70;1;2026-12-18;1;2\n" + // cancelled
	"2026-12-18;WXYZF29;0;13,565;1;090000018;10;1;2026-12-18;1;2\n"

func tradeArchive(t *testing.T, content string) []byte {
	t.Helper()
	var out bytes.Buffer
	w := zip.NewWriter(&out)
	f, err := w.Create("trades.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Write([]byte(content)); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func intraday(t *testing.T, answer []byte) ([]market.IntradayDay, error) {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/rapinegocios/tickercsv/2026-12-18" {
			t.Errorf("asked for %s", r.URL.Path)
		}
		_, _ = w.Write(answer)
	}))
	defer server.Close()
	return b3.NewClient(b3.Hosts{Trades: server.URL}).Intraday(t.Context(), calendar.Date(2026, 12, 18), []string{"ABCD3", "NONE3"})
}

func TestIntraday(t *testing.T) {
	days, err := intraday(t, tradeArchive(t, tradeHeader+tradeRows))
	if err != nil || len(days) != 1 || days[0].Ticker != "ABCD3" || len(days[0].Bars) != 2 {
		t.Fatalf("days = %+v, %v", days, err)
	}
	first, last := days[0].Bars[0], days[0].Bars[1]
	if first.Start.Format("15:04") != "10:00" || first.Open != 9.99 || first.High != 10.5 || first.Low != 9.99 || first.Close != 10.5 ||
		first.Trades != 3 || first.Quantity != 400 || first.Volume != 4099 {
		t.Errorf("first = %+v", first)
	}
	if last.Start.Format("15:04") != "18:05" || last.Close != 11 || last.Volume != 3300 {
		t.Errorf("last = %+v", last)
	}
}

func TestIntradayOfADayThatIsNotPublished(t *testing.T) {
	if _, err := intraday(t, nil); !errors.Is(err, market.ErrNotPublished) {
		t.Errorf("error = %v", err)
	}
}

func TestIntradayRejectsDamagedFiles(t *testing.T) {
	row := "2026-12-18;ABCD3;0;10,500;200;100200000;30;1;2026-12-18;1;2\n"
	for name, content := range map[string]string{
		"no header":    row,
		"other header": strings.Replace(tradeHeader, "PrecoNegocio", "Preco", 1) + row,
		"short row":    tradeHeader + "2026-12-18;ABCD3;0;10,500\n",
		"price":        tradeHeader + strings.Replace(row, "10,500", "10.5", 1),
		"no price":     tradeHeader + strings.Replace(row, "10,500", "0,000", 1),
		"quantity":     tradeHeader + strings.Replace(row, ";200;", ";-2;", 1),
		"hour":         tradeHeader + strings.Replace(row, "100200000", "250000000", 1),
		"other day":    tradeHeader + strings.Replace(row, "2026-12-18;ABCD3", "2026-12-17;ABCD3", 1),
		"long line":    tradeHeader + strings.Repeat("x", 10000) + "\n",
	} {
		if days, err := intraday(t, tradeArchive(t, content)); err == nil {
			t.Errorf("%s: accepted %+v", name, days)
		}
	}
	if _, err := intraday(t, []byte("not an archive")); err == nil {
		t.Error("accepted something that is not an archive")
	}
}
