package bcb_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/infrastructure/bcb"
)

func client(t *testing.T, selic, cdi string) bcb.Client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		answer := selic
		if strings.Contains(r.URL.Path, ".4389/") {
			answer = cdi
		}
		q := r.URL.Query()
		if q.Get("formato") != "json" || q.Get("dataInicial") != "01/12/2026" || q.Get("dataFinal") != "03/12/2026" {
			t.Errorf("query = %s", r.URL.RawQuery)
		}
		if answer == "" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write([]byte(answer))
	}))
	t.Cleanup(server.Close)
	return bcb.NewClient(server.URL)
}

func TestRates(t *testing.T) {
	from, to := calendar.Date(2026, 12, 1), calendar.Date(2026, 12, 3)
	got, err := client(t, `[{"data":"01/12/2026","valor":"13.65"},{"data":"02/12/2026","valor":"13.50"}]`,
		`[{"data":"01/12/2026","valor":"13.64"}]`).Rates(t.Context(), from, to)
	if err != nil || len(got) != 2 || !got[0].Date.Equal(from) || got[0].Selic != 0.1365 || got[0].CDI == nil || *got[0].CDI != 0.1364 ||
		got[1].Selic != 0.135 || got[1].CDI != nil {
		t.Errorf("Rates() = %+v, %v", got, err)
	}
	if got, err := client(t, "", "").Rates(t.Context(), from, to); err != nil || len(got) != 0 {
		t.Errorf("no values: %v, %v", got, err)
	}
	for _, body := range []string{`<html>`, `[{"data":"2026-12-01","valor":"1"}]`, `[{"data":"01/12/2026","valor":"x"}]`,
		`[{"data":"01/12/2026","valor":"-1"}]`, `[{"data":"01/12/2026","valor":"NaN"}]`, `[{"data":"01/12/2026","valor":"1000"}]`} {
		if got, err := client(t, body, "").Rates(t.Context(), from, to); err == nil {
			t.Errorf("%s: accepted as %+v", body, got)
		}
	}
}
