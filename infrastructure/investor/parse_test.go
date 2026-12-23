package investor

import (
	"errors"
	"testing"

	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/portfolio"
)

// The headers are those of the exports; every value is made up.
var tradesHeader = []string{"Data do Negócio", "Tipo de Movimentação", "Mercado", "Prazo/Vencimento", "Instituição",
	"Código de Negociação", "Quantidade", "Preço", "Valor"}

var movementsHeader = []string{"Entrada/Saída", "Data", "Movimentação", "Produto", "Instituição", "Quantidade",
	"Preço unitário", "Valor da Operação"}

func TestParseTrades(t *testing.T) {
	content := workbook(t, [][]string{
		tradesHeader,
		{"05/01/2026", "Compra", "Mercado à Vista", "-", "CORRETORA X", "ABCD4", "100", "10.5", "1050"},
		{"06/01/2026", "Venda", "Mercado Fracionário", "-", "CORRETORA X", "ABCD4F", "7", "11,25", "78,75"},
		{"07/01/2026", "Compra", "Opção de Compra", "16/01/2026", "CORRETORA X", "ABCDA120", "100", "0.3", "30"},
		{"08/01/2026", "Compra", "Mercado à Vista", "-", "CORRETORA X", "ABCD4", "x", "10", "10"},
		{"46031", "Compra", "Mercado à Vista", "-", "CORRETORA X", "WXYZ11", "2", "R$ 100,00", "R$ 200,00"},
	})
	got, err := Parse(content)
	if err != nil {
		t.Fatal(err)
	}
	if got.Kind != portfolio.Trades || len(got.Lines) != 3 || len(got.Skipped) != 2 {
		t.Fatalf("export = %+v", got)
	}
	want := []portfolio.Line{
		{Row: 2, Movement: portfolio.Movement{Date: calendar.Date(2026, 1, 5), Ticker: "ABCD4", Kind: portfolio.Buy, Quantity: 100, Price: 105_000}},
		{Row: 3, Movement: portfolio.Movement{Date: calendar.Date(2026, 1, 6), Ticker: "ABCD4", Kind: portfolio.Sell, Quantity: 7, Price: 112_500}},
		// 46031 is how a spreadsheet counts the 9th of January of 2026.
		{Row: 6, Movement: portfolio.Movement{Date: calendar.Date(2026, 1, 9), Ticker: "WXYZ11", Kind: portfolio.Buy, Quantity: 2, Price: 1_000_000}},
	}
	for i, w := range want {
		if l := got.Lines[i]; l.Row != w.Row || !l.Date.Equal(w.Date) || l.Ticker != w.Ticker || l.Kind != w.Kind || l.Quantity != w.Quantity || l.Price != w.Price {
			t.Errorf("line %d = %+v, want %+v", i, l, w)
		}
	}
	if s := got.Skipped; s[0] != (portfolio.Skipped{Row: 4, Reason: portfolio.NotAShare}) || s[1] != (portfolio.Skipped{Row: 5, Reason: portfolio.Unreadable}) {
		t.Errorf("skipped = %+v", s)
	}
}

func TestParseMovements(t *testing.T) {
	content := workbook(t, [][]string{
		{"Movimentação da conta"},
		movementsHeader,
		{"Credito", "15/01/2026", "Dividendo", "ABCD4 - ABCD SA", "CORRETORA X", "100", "0.25", "25"},
		{"Credito", "16/01/2026", "Juros Sobre Capital Próprio", "ABCD4 - ABCD SA", "CORRETORA X", "100", "0.1", "8.5"},
		{"Credito", "17/01/2026", "Rendimento", "WXYZ11 - FUNDO", "CORRETORA X", "2", "1", "2"},
		{"Credito", "18/01/2026", "Desdobro", "ABCD4 - ABCD SA", "CORRETORA X", "100", "-", "-"},
		{"Debito", "19/01/2026", "Grupamento", "EFGH3 - EFGH SA", "CORRETORA X", "90", "-", "-"},
		{"Credito", "20/01/2026", "Bonificação em Ativos", "ABCD4 - ABCD SA", "CORRETORA X", "10", "4", "-"},
		{"Credito", "21/01/2026", "Transferência - Liquidação", "ABCD4 - ABCD SA", "CORRETORA X", "100", "10", "1000"},
		{"Credito", "22/01/2026", "Leilão de Fração", "ABCD4 - ABCD SA", "CORRETORA X", "-", "-", "3"},
	})
	got, err := Parse(content)
	if err != nil {
		t.Fatal(err)
	}
	if got.Kind != portfolio.Movements || len(got.Lines) != 6 || len(got.Skipped) != 2 {
		t.Fatalf("export = %+v", got)
	}
	kinds := []portfolio.Kind{portfolio.Dividend, portfolio.InterestOnEquity, portfolio.Income, portfolio.Split, portfolio.ReverseSplit, portfolio.Bonus}
	for i, k := range kinds {
		if got.Lines[i].Kind != k {
			t.Errorf("line %d = %+v, want %s", i, got.Lines[i], k)
		}
	}
	if l := got.Lines[0]; l.Value != 250_000 || l.Ticker != "ABCD4" || l.Row != 3 {
		t.Errorf("dividend = %+v", l)
	}
	if l := got.Lines[4]; l.Ticker != "EFGH3" || l.Quantity != 90 {
		t.Errorf("reverse split = %+v", l)
	}
	if l := got.Lines[5]; l.Quantity != 10 || l.Price != 40_000 {
		t.Errorf("bonus = %+v", l)
	}
	want := []portfolio.Skipped{{Row: 9, Reason: portfolio.Settlement}, {Row: 10, Reason: portfolio.Unhandled, Detail: "Leilão de Fração"}}
	for i, w := range want {
		if got.Skipped[i] != w {
			t.Errorf("skipped %d = %+v, want %+v", i, got.Skipped[i], w)
		}
	}
}

func TestParseRefusesAnotherSpreadsheet(t *testing.T) {
	if _, err := Parse(workbook(t, [][]string{{"Name", "Amount"}, {"x", "1"}})); !errors.Is(err, portfolio.ErrUnknownFile) {
		t.Errorf("err = %v", err)
	}
}

func TestReaderSpeaksTheDomain(t *testing.T) {
	if _, err := (Reader{}).Read([]byte("not a zip")); !errors.Is(err, portfolio.ErrUnknownFile) {
		t.Errorf("not a workbook: %v", err)
	}
	if got, err := (Reader{}).Read(workbook(t, [][]string{tradesHeader})); err != nil || got.Kind != portfolio.Trades {
		t.Errorf("empty export = %+v, %v", got, err)
	}
}
