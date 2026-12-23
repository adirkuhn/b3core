package main

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/fundamentals"
)

func TestReportShowsWhatTheScreenerUses(t *testing.T) {
	const cnpj = "11.111.111/0001-11"
	filing := fundamentals.Filing{FiledFor: calendar.Date(2025, 12, 31), Version: 2}
	year := fundamentals.Flow{CNPJ: cnpj, Basis: fundamentals.Consolidated, Start: calendar.Date(2025, 1, 1), End: calendar.Date(2025, 12, 31), ControllerIncome: 1_000_000, EPS: 1}
	s := fundamentals.Statements{
		Flows: []fundamentals.Filed[fundamentals.Flow]{{Value: year, Filing: filing},
			{Value: fundamentals.Flow{CNPJ: "other", Basis: fundamentals.Consolidated, Start: year.Start, End: year.End}, Filing: filing}},
		// A count stated in thousands: a thousand shares for a profit of a million at 1 per share.
		Capital: []fundamentals.Filed[fundamentals.Capital]{{Value: fundamentals.Capital{CNPJ: cnpj, End: year.End, Ordinary: 1000}, Filing: filing}},
	}
	companies := []fundamentals.Company{{CNPJ: cnpj, Name: "Example", Sector: "Bancos"}, {CNPJ: "other"}}
	var out bytes.Buffer
	if err := report(&out, cnpj, s, companies); err != nil {
		t.Fatal(err)
	}
	var got summary
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Flows) != 1 || got.Trailing == nil || got.Shares.Ordinary != 1_000_000 || !got.Shares.Verified || got.Basis != fundamentals.Consolidated || !got.SharesInThousands || !got.Financial ||
		got.Company == nil || got.CompaniesInFCA != 2 || got.Flows[0].Version != 2 {
		t.Errorf("summary = %s", out.String())
	}
	if err := report(&out, "22.222.222/0001-22", s, companies); err == nil {
		t.Error("an unknown CNPJ is no error")
	}
}
