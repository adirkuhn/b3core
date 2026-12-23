package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/fundamentals"
)

func TestAuditFlagsWhatTheScreenerCannotRead(t *testing.T) {
	const good, odd, unlisted = "11.111.111/0001-11", "22.222.222/0001-22", "33.333.333/0001-33"
	filing := fundamentals.Filing{FiledFor: calendar.Date(2025, 12, 31), Version: 1}
	year := func(cnpj string, revenue fundamentals.Money, eps float64) fundamentals.Filed[fundamentals.Flow] {
		return fundamentals.Filed[fundamentals.Flow]{Filing: filing, Value: fundamentals.Flow{CNPJ: cnpj, Basis: fundamentals.Consolidated, Start: calendar.Date(2025, 1, 1),
			End: calendar.Date(2025, 12, 31), Revenue: revenue, EBIT: 10, NetIncome: 1000, ControllerIncome: 1000, EPS: eps, ValueAdded: true}}
	}
	balance := func(cnpj string, equity fundamentals.Money) fundamentals.Filed[fundamentals.Balance] {
		return fundamentals.Filed[fundamentals.Balance]{Filing: filing, Value: fundamentals.Balance{CNPJ: cnpj, Basis: fundamentals.Consolidated, End: calendar.Date(2025, 12, 31),
			Cash: 1, Equity: equity}}
	}
	capital := func(cnpj string, n int64) fundamentals.Filed[fundamentals.Capital] {
		return fundamentals.Filed[fundamentals.Capital]{Filing: filing, Value: fundamentals.Capital{CNPJ: cnpj, End: calendar.Date(2025, 12, 31), Ordinary: n}}
	}
	s := fundamentals.Statements{
		Flows:    []fundamentals.Filed[fundamentals.Flow]{year(good, 100, 1), year(odd, 0, 1), year(unlisted, 100, 1)},
		Balances: []fundamentals.Filed[fundamentals.Balance]{balance(good, 50), balance(odd, -5), balance(unlisted, 50)},
		// odd: 5 shares for 1000 of profit at 1 a share agrees with nothing.
		Capital: []fundamentals.Filed[fundamentals.Capital]{capital(good, 1000), capital(odd, 5), capital(unlisted, 1000)},
	}
	listed := func(cnpj, ticker string) fundamentals.Company {
		return fundamentals.Company{CNPJ: cnpj, Name: cnpj, Listings: []fundamentals.Listing{{Ticker: ticker, Class: fundamentals.Ordinary}}}
	}
	companies := []fundamentals.Company{listed(good, "GOOD3"), listed(odd, "ODDS3"), {CNPJ: unlisted},
		listed("44.444.444/0001-44", "NONE3")}
	var out bytes.Buffer
	if err := audit(&out, s, companies, true); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 3 {
		t.Fatalf("lines = %s", out.String())
	}
	var first, second audited
	var summary map[string]auditSummary
	for i, into := range []any{&first, &second, &summary} {
		if err := json.Unmarshal([]byte(lines[i]), into); err != nil {
			t.Fatal(err)
		}
	}
	if first.CNPJ != odd || strings.Join(first.Flags, ",") != "no_revenue,equity_not_positive,shares_unverified" {
		t.Errorf("odd = %+v", first)
	}
	if second.CNPJ != "44.444.444/0001-44" || strings.Join(second.Flags, ",") != "no_statements" {
		t.Errorf("listed without statements = %+v", second)
	}
	if got := summary["summary"]; got.Companies != 3 || got.Clean != 1 || got.Flags["shares_unverified"] != 1 {
		t.Errorf("summary = %+v", got)
	}
}

func TestAuditTellsTheBasisScalesAndJumps(t *testing.T) {
	const solo = "55.555.555/0001-55"
	year := func(y int, scale string) fundamentals.Filed[fundamentals.Flow] {
		return fundamentals.Filed[fundamentals.Flow]{Filing: fundamentals.Filing{FiledFor: calendar.Date(y, 12, 31), Version: 1, Scale: scale},
			Value: fundamentals.Flow{CNPJ: solo, Basis: fundamentals.Individual, Start: calendar.Date(y, 1, 1), End: calendar.Date(y, 12, 31),
				Revenue: 100, EBIT: 10, NetIncome: 1000, ControllerIncome: 1000, EPS: 1, ValueAdded: true}}
	}
	count := func(end time.Time, n int64) fundamentals.Filed[fundamentals.Capital] {
		return fundamentals.Filed[fundamentals.Capital]{Filing: fundamentals.Filing{FiledFor: end}, Value: fundamentals.Capital{CNPJ: solo, End: end, Ordinary: n}}
	}
	s := fundamentals.Statements{
		Flows: []fundamentals.Filed[fundamentals.Flow]{year(2024, "MIL"), year(2025, "UNIDADE")},
		Balances: []fundamentals.Filed[fundamentals.Balance]{{Filing: fundamentals.Filing{FiledFor: calendar.Date(2025, 12, 31)},
			Value: fundamentals.Balance{CNPJ: solo, Basis: fundamentals.Individual, End: calendar.Date(2025, 12, 31), Cash: 1, Equity: 10}}},
		// A grouping of 10 for 1 after the year end.
		Capital: []fundamentals.Filed[fundamentals.Capital]{count(calendar.Date(2025, 12, 31), 1000), count(calendar.Date(2026, 3, 31), 100)},
	}
	var out bytes.Buffer
	if err := audit(&out, s, []fundamentals.Company{{CNPJ: solo, Listings: []fundamentals.Listing{{Ticker: "SOLO3"}}}}, true); err != nil {
		t.Fatal(err)
	}
	var got audited
	if err := json.Unmarshal([]byte(strings.Split(out.String(), "\n")[0]), &got); err != nil {
		t.Fatal(err)
	}
	if strings.Join(got.Flags, ",") != "individual,scale_mismatch,shares_jump" || got.SharesRatio != 1 || got.Shares != 100 {
		t.Errorf("audited = %+v", got)
	}
}
