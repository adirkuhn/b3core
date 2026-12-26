package cvm

import (
	"archive/zip"
	"bytes"
	"slices"
	"strings"
	"testing"

	"golang.org/x/text/encoding/charmap"

	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/fundamentals"
)

// archive writes CSVs in latin-1 into a zip, as the CVM does.
func archive(t *testing.T, files map[string]string) *zip.Reader {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for name, content := range files {
		f, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		latin, err := charmap.ISO8859_1.NewEncoder().String(content)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Write([]byte(latin)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	r, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

const (
	flowHeader    = "CNPJ_CIA;DT_REFER;VERSAO;DENOM_CIA;CD_CVM;GRUPO_DFP;MOEDA;ESCALA_MOEDA;ORDEM_EXERC;DT_INI_EXERC;DT_FIM_EXERC;CD_CONTA;DS_CONTA;VL_CONTA;ST_CONTA_FIXA\n"
	balanceHeader = "CNPJ_CIA;DT_REFER;VERSAO;DENOM_CIA;CD_CVM;GRUPO_DFP;MOEDA;ESCALA_MOEDA;ORDEM_EXERC;DT_FIM_EXERC;CD_CONTA;DS_CONTA;VL_CONTA;ST_CONTA_FIXA\n"
	capitalHeader = "CNPJ_CIA;DT_REFER;VERSAO;DENOM_CIA;QT_ACAO_ORDIN_CAP_INTEGR;QT_ACAO_PREF_CAP_INTEGR;QT_ACAO_TOTAL_CAP_INTEGR;QT_ACAO_ORDIN_TESOURO;QT_ACAO_PREF_TESOURO;QT_ACAO_TOTAL_TESOURO\n"
	oil           = "11.111.111/0001-11;2025-12-31;%s;OLEO S.A.;009999;DF Consolidado;REAL;MIL;%s;"
	bank          = "22.222.222/0001-22;2025-12-31;1;BANCO S.A.;001111;DF Consolidado;REAL;UNIDADE;ÚLTIMO;"
)

func rows(prefix string, lines ...string) string {
	var b strings.Builder
	for _, l := range lines {
		b.WriteString(prefix + l + "\n")
	}
	return b.String()
}

func fill(format string, args ...string) string {
	out := format
	for _, a := range args {
		out = strings.Replace(out, "%s", a, 1)
	}
	return out
}

func TestReadStatements(t *testing.T) {
	last, before := fill(oil, "2", "ÚLTIMO"), fill(oil, "2", "PENÚLTIMO")
	old := fill(oil, "1", "ÚLTIMO") // an older version of the same filing
	dre := flowHeader +
		rows(last+"2025-01-01;2025-12-31;",
			"3.01;Receita de Venda de Bens e/ou Serviços;497549000.0000000000;S",
			"3.05;Resultado Antes do Resultado Financeiro e dos Tributos;145628000.0000000000;S",
			"3.11;Lucro/Prejuízo Consolidado do Período;110605000.0000000000;S",
			"3.11.01;Atribuído a Sócios da Empresa Controladora;110129000.0000000000;S",
			"3.99.01.01;ON;8.54;N") +
		rows(before+"2024-01-01;2024-12-31;", "3.01;Receita de Venda de Bens e/ou Serviços;490829000.0000000000;S") +
		rows(old+"2025-01-01;2025-12-31;", "3.01;Receita de Venda de Bens e/ou Serviços;1.0000000000;S") +
		// A bank names its profit at another code.
		rows(bank+"2025-01-01;2025-12-31;",
			"3.01;Receitas de Intermediação Financeira;319462104.0000000000;S",
			"3.09;Lucro ou Prejuízo Líquido Consolidado do Período;30000000.0000000000;S",
			"3.09.01;Atribuído a Sócios da Empresa Controladora;29000000.0000000000;S")
	dva := flowHeader + rows(last+"2025-01-01;2025-12-31;",
		"7.04.01;Depreciação, Amortização e Exaustão;-84388000.0000000000;S",
		"7.08.04;Remuneração de Capitais Próprios;110605000.0000000000;S",
		"7.08.04.01;Juros sobre o Capital Próprio;30682000.0000000000;S",
		"7.08.04.02;Dividendos;10554000.0000000000;S")
	bpa := balanceHeader + rows(last+"2025-12-31;",
		"1.01.01;Caixa e Equivalentes de Caixa;35608000.0000000000;S",
		"1.01.02;Aplicações Financeiras;15000000.0000000000;S",
		"1.01.02.01;Aplicações Financeiras Avaliadas a Valor Justo;9.0000000000;S")
	bpp := balanceHeader + rows(last+"2025-12-31;",
		"2.01.04;Empréstimos e Financiamentos;67253000.0000000000;S",
		"2.02.01;Empréstimos e Financiamentos;316772000.0000000000;S",
		"2.03;Patrimônio Líquido Consolidado;417587000.0000000000;S",
		"2.03.09;Participação dos Acionistas Não Controladores;1801000.0000000000;S") +
		rows(bank+"2025-12-31;",
			"2.08;Patrimônio Líquido Consolidado;200000000.0000000000;S",
			"2.08.11;Participação de Acionistas Não Controladores;5000000.0000000000;S")
	capital := capitalHeader +
		"11.111.111/0001-11;2025-12-31;2;OLEO S.A.;7442231382;5446501379;12888732761;10;20;30\n" +
		"11.111.111/0001-11;2025-12-31;1;OLEO S.A.;1;1;2;0;0;0\n"
	r := archive(t, map[string]string{
		"dfp_cia_aberta_DRE_con_2025.csv": dre, "dfp_cia_aberta_DVA_con_2025.csv": dva,
		"dfp_cia_aberta_BPA_con_2025.csv": bpa, "dfp_cia_aberta_BPP_con_2025.csv": bpp,
		"dfp_cia_aberta_composicao_capital_2025.csv": capital,
		"dfp_cia_aberta_DRE_ind_2025.csv":            "ignored",
	})
	got, err := ReadStatements(r)
	if err != nil {
		t.Fatal(err)
	}
	flows := map[string]fundamentals.Filed[fundamentals.Flow]{}
	for _, f := range got.Flows {
		flows[f.Value.CNPJ+f.Value.Start.Format("2006")] = f
	}
	if len(got.Flows) != 3 {
		t.Fatalf("flows = %+v", got.Flows)
	}
	oil25 := flows["11.111.111/0001-112025"]
	want := fundamentals.Flow{CNPJ: "11.111.111/0001-11", Basis: fundamentals.Consolidated, Start: calendar.Date(2025, 1, 1), End: calendar.Date(2025, 12, 31),
		Revenue: 497_549_000_000, EBIT: 145_628_000_000, NetIncome: 110_605_000_000, ControllerIncome: 110_129_000_000,
		DandA: -84_388_000_000, InterestOnEquity: 30_682_000_000, Dividends: 10_554_000_000, EPS: 8.54, ValueAdded: true}
	if oil25.Value != want || oil25.Version != 2 || !oil25.FiledFor.Equal(calendar.Date(2025, 12, 31)) || oil25.CVMCode != "009999" || oil25.Scale != "MIL" {
		t.Errorf("oil 2025 = %+v", oil25)
	}
	// Without a statement of value added, its figures are unknown, not zero.
	if f := flows["11.111.111/0001-112024"]; f.Value.Revenue != 490_829_000_000 || f.Value.ValueAdded {
		t.Errorf("oil 2024 = %+v", f)
	}
	if f := flows["22.222.222/0001-222025"]; f.Value.NetIncome != 30_000_000 || f.Value.ControllerIncome != 29_000_000 {
		t.Errorf("bank = %+v", f)
	}
	if len(got.Balances) != 2 {
		t.Fatalf("balances = %+v", got.Balances)
	}
	for _, b := range got.Balances {
		switch b.Value.CNPJ {
		case "11.111.111/0001-11":
			if b.Value.Cash != 35_608_000_000 || b.Value.Investments != 15_000_000_000 || b.Value.ShortDebt != 67_253_000_000 ||
				b.Value.LongDebt != 316_772_000_000 || b.Value.Equity != 417_587_000_000 || b.Value.Minority != 1_801_000_000 {
				t.Errorf("oil balance = %+v", b)
			}
		default:
			if b.Value.Equity != 200_000_000 || b.Value.Minority != 5_000_000 {
				t.Errorf("bank balance = %+v", b)
			}
		}
	}
	if len(got.Capital) != 1 || got.Capital[0].Value.Ordinary != 7442231382 || got.Capital[0].Value.TreasuryPreferred != 20 || got.Capital[0].Version != 2 {
		t.Errorf("capital = %+v", got.Capital)
	}
}

func TestReadRegister(t *testing.T) {
	geral := "CNPJ_Companhia;Data_Referencia;Versao;ID_Documento;Nome_Empresarial;Data_Nome_Empresarial;Nome_Empresarial_Anterior;Data_Constituicao;Codigo_CVM;Data_Registro_CVM;Categoria_Registro_CVM;Data_Categoria_Registro_CVM;Situacao_Registro_CVM;Data_Situacao_Registro_CVM;Pais_Origem;Pais_Custodia_Valores_Mobiliarios;Setor_Atividade;Descricao_Atividade;Situacao_Emissor;Data_Situacao_Emissor;Especie_Controle_Acionario;Data_Especie_Controle_Acionario;Dia_Encerramento_Exercicio_Social;Mes_Encerramento_Exercicio_Social;Data_Alteracao_Exercicio_Social;Pagina_Web\n" +
		"11.111.111/0001-11;2026-01-01;1;1;OLEO S.A.;;;1953-10-03;009999;1977-07-20;Categoria A;2010-01-01;Ativo;1977-07-20;Brasil;Brasil;Petróleo e Gás;Pesquisa \"e\" lavra;Fase Operacional;1977-07-20;Estatal;;31;12;;x\n" +
		"11.111.111/0001-11;2026-01-01;2;2;OLEO S.A.;;;1953-10-03;009999;1977-07-20;Categoria A;2010-01-01;Ativo;1977-07-20;Brasil;Brasil;Petróleo e Gás;Pesquisa;Fase Operacional;1977-07-20;Estatal;;31;12;;x\n" +
		"33.333.333/0001-33;2026-01-01;1;3;GONE S.A.;;;1953-10-03;007777;1977-07-20;Categoria A;2010-01-01;Cancelado;1977-07-20;Brasil;Brasil;Bancos;x;Fase Operacional;1977-07-20;Privado;;31;12;;x\n"
	header := "CNPJ_Companhia;Data_Referencia;Versao;ID_Documento;Nome_Empresarial;Valor_Mobiliario;Sigla_Classe_Acao_Preferencial;Classe_Acao_Preferencial;Codigo_Negociacao;Composicao_BDR_Unit;Mercado;Sigla_Entidade_Administradora;Entidade_Administradora;Data_Inicio_Negociacao;Data_Fim_Negociacao;Segmento;Data_Inicio_Listagem;Data_Fim_Listagem\n"
	line := func(version, kind, ticker, market, end string) string {
		return "11.111.111/0001-11;2026-01-01;" + version + ";2;OLEO S.A.;" + kind + ";;;" + ticker + ";;" + market + ";B3;B3;2018-05-14;" + end + ";N2;1977-07-20;\n"
	}
	valores := header + line("2", "Ações Ordinárias", "OLEO3", "Bolsa", "") + line("2", "Ações Preferenciais", "OLEO4", "Bolsa", "") +
		line("2", "Debêntures", "", "Balcão Não-Organizado", "") + line("2", "Ações Preferenciais", "123456", "Bolsa", "") +
		line("2", "Ações Ordinárias", "OLEO5", "Bolsa", "2020-01-01") + line("1", "Ações Ordinárias", "OLDY3", "Bolsa", "") +
		// The same ticker filed again as preferred (CRTE3), and an ordinary
		// share filed as preferred (MGLU3): the number of the ticker tells.
		line("2", "Ações Preferenciais", "OLEO3", "Bolsa", "") + line("2", "Ações Preferenciais", "OLEP3", "Bolsa", "")
	r := archive(t, map[string]string{"fca_cia_aberta_geral_2026.csv": geral, "fca_cia_aberta_valor_mobiliario_2026.csv": valores})
	got, err := ReadRegister(r)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("companies = %+v", got)
	}
	c := got[0]
	if c.CNPJ != "11.111.111/0001-11" || c.CVMCode != "009999" || c.Name != "OLEO S.A." || c.Sector != "Petróleo e Gás" || c.Activity != "Pesquisa" {
		t.Errorf("company = %+v", c)
	}
	want := []fundamentals.Listing{{Ticker: "OLEO3", Class: fundamentals.Ordinary}, {Ticker: "OLEO4", Class: fundamentals.Preferred},
		{Ticker: "OLEP3", Class: fundamentals.Ordinary}}
	if !slices.Equal(c.Listings, want) {
		t.Errorf("listings = %+v", c.Listings)
	}
}

// Cases from the audit of the real archives.
func TestReadStatementsOfEveryKind(t *testing.T) {
	const (
		solo   = "33.333.333/0001-33;2025-12-31;1;SOLO S.A.;003333;DF Individual;REAL;MIL;ÚLTIMO;"
		zeros  = "44.444.444/0001-44;2025-12-31;1;ZERO S.A.;004444;DF Consolidado;REAL;MIL;ÚLTIMO;"
		zerosI = "44.444.444/0001-44;2025-12-31;1;ZERO S.A.;004444;DF Individual;REAL;MIL;ÚLTIMO;"
		blank  = "55.555.555/0001-55;2025-12-31;1;BLANK S.A.;005555;DF Consolidado;REAL;MIL;ÚLTIMO;"
	)
	conDRE := flowHeader +
		// All zero: as if not filed (RIO PARANAPANEMA).
		rows(zeros+"2025-01-01;2025-12-31;", "3.01;Receita;0.0000000000;S", "3.11;Lucro/Prejuízo Consolidado do Período;0.0000000000;S") +
		// The controller's share left blank (MOVIDA), and the ON profit per
		// share on the second line (VALE).
		rows(blank+"2025-01-01;2025-12-31;",
			"3.01;Receita de Venda de Bens e/ou Serviços;1000.0000000000;S",
			"3.11;Lucro/Prejuízo Consolidado do Período;318364.0000000000;S",
			"3.11.01;Atribuído a Sócios da Empresa Controladora;0.0000000000;S",
			"3.11.02;Atribuído a Sócios Não Controladores;0.0000000000;S",
			"3.99.01.01;PNA;0.0000000000;S",
			"3.99.01.02;ON;3.24;S")
	indDRE := flowHeader +
		rows(solo+"2025-01-01;2025-12-31;",
			"3.01;Receita de Venda de Bens e/ou Serviços;1259476.0000000000;S",
			"3.05;Resultado Antes do Resultado Financeiro e dos Tributos;389782.0000000000;S",
			"3.11;Lucro/Prejuízo do Período;250847.0000000000;S",
			"3.99.01.01;ON;1.5;S") +
		rows(zerosI+"2025-01-01;2025-12-31;", "3.01;Receita;77.0000000000;S", "3.11;Lucro/Prejuízo do Período;7.0000000000;S")
	indBPP := balanceHeader + rows(solo+"2025-12-31;", "2.03;Patrimônio Líquido;1240831.0000000000;S")
	got, err := ReadStatements(archive(t, map[string]string{
		"dfp_cia_aberta_DRE_con_2025.csv": conDRE, "dfp_cia_aberta_DRE_ind_2025.csv": indDRE, "dfp_cia_aberta_BPP_ind_2025.csv": indBPP,
	}))
	if err != nil {
		t.Fatal(err)
	}
	flows := map[string]fundamentals.Flow{}
	for _, f := range got.Flows {
		flows[f.Value.CNPJ[:2]+string(f.Value.Basis)] = f.Value
	}
	if len(got.Flows) != 3 {
		t.Fatalf("flows = %+v", got.Flows)
	}
	if f := flows["33individual"]; f.Revenue != 1_259_476_000 || f.EBIT != 389_782_000 || f.NetIncome != 250_847_000 ||
		f.ControllerIncome != 250_847_000 || f.EPS != 1.5 {
		t.Errorf("individual = %+v", f)
	}
	if f := flows["44individual"]; f.Revenue != 77_000 {
		t.Errorf("all zero consolidated, real individual = %+v", flows)
	}
	if f := flows["55consolidated"]; f.ControllerIncome != 318_364_000 || f.EPS != 3.24 {
		t.Errorf("blank controller = %+v", f)
	}
	if len(got.Balances) != 1 || got.Balances[0].Value.Basis != fundamentals.Individual || got.Balances[0].Value.Equity != 1_240_831_000 {
		t.Errorf("balances = %+v", got.Balances)
	}
}

func TestReadStatementsTellsWhenEachPeriodWasMadePublic(t *testing.T) {
	const header = "CNPJ_CIA;DT_REFER;VERSAO;DENOM_CIA;CD_CVM;CATEG_DOC;ID_DOC;DT_RECEB;LINK_DOC\n"
	index := header +
		"11.111.111/0001-11;2025-09-30;2;OLEO S.A.;009999;ITR;2;2025-11-20;https://example.invalid/2\n" +
		"11.111.111/0001-11;2025-09-30;1;OLEO S.A.;009999;ITR;1;2025-11-05;https://example.invalid/1\n" +
		"11.111.111/0001-11;2025-06-30;1;OLEO S.A.;009999;ITR;3;2025-08-06;https://example.invalid/3\n" +
		"bad;2025-06-30;1;X;1;ITR;4;2025-08-06;x\n" +
		"22.222.222/0001-22;2025-06-30;1;BANCO S.A.;001111;ITR;5;not a date;x\n"
	got, err := ReadStatements(archive(t, map[string]string{"itr_cia_aberta_2025.csv": index}))
	if err != nil {
		t.Fatal(err)
	}
	slices.SortFunc(got.Releases, func(a, b fundamentals.Release) int { return a.PeriodEnd.Compare(b.PeriodEnd) })
	// The first version made the results public; a correction does not.
	want := []fundamentals.Release{
		{CNPJ: "11.111.111/0001-11", PeriodEnd: calendar.Date(2025, 6, 30), Received: calendar.Date(2025, 8, 6)},
		{CNPJ: "11.111.111/0001-11", PeriodEnd: calendar.Date(2025, 9, 30), Received: calendar.Date(2025, 11, 5)},
	}
	if !slices.Equal(got.Releases, want) {
		t.Errorf("releases = %+v", got.Releases)
	}
}
