package fundamentals_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	appfundamentals "github.com/adirkuhn/b3core/application/fundamentals"
	"github.com/adirkuhn/b3core/application/market"
	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/domain/fundamentals"
)

type inTx struct{}

type transactor struct{}

func (transactor) WithTenant(ctx context.Context, _ uuid.UUID, fn func(ctx context.Context) error) error {
	return fn(context.WithValue(ctx, inTx{}, true))
}

type clock struct{}

func (clock) Now() time.Time { return calendar.Date(2026, 12, 23) }

type source struct {
	published map[string]string // archive → stamp
	read      []string
	asked     []string
}

func (s *source) Stamp(_ context.Context, a appfundamentals.Archive) (string, error) {
	s.asked = append(s.asked, a.Name())
	stamp, ok := s.published[a.Name()]
	if !ok {
		return "", fundamentals.ErrNotPublished
	}
	return stamp, nil
}

func (s *source) Statements(_ context.Context, a appfundamentals.Archive) (fundamentals.Statements, error) {
	s.read = append(s.read, a.Name())
	return fundamentals.Statements{Flows: []fundamentals.Filed[fundamentals.Flow]{{}}, Capital: []fundamentals.Filed[fundamentals.Capital]{{}}}, nil
}

func (s *source) Register(_ context.Context, a appfundamentals.Archive) ([]fundamentals.Company, error) {
	s.read = append(s.read, a.Name())
	return []fundamentals.Company{{CNPJ: "x"}}, nil
}

type store struct {
	stamps map[string]string
	events []string
}

func (s *store) Stamps(context.Context) (map[string]string, error) { return s.stamps, nil }

func (s *store) SaveStatements(ctx context.Context, st fundamentals.Statements) (int, error) {
	if ctx.Value(inTx{}) == nil {
		return 0, errors.New("outside a transaction")
	}
	return len(st.Flows) + len(st.Balances) + len(st.Capital), nil
}

func (s *store) SaveRegister(_ context.Context, c []fundamentals.Company) (int, error) {
	return len(c), nil
}

func (s *store) SetStamp(_ context.Context, name, stamp string) error {
	s.stamps[name] = stamp
	return nil
}

func (s *store) Record(ctx context.Context, e events.Event) error {
	if ctx.Value(inTx{}) == nil {
		return errors.New("outside a transaction")
	}
	s.events = append(s.events, e.Type)
	return nil
}

func system() events.Origin {
	return events.Origin{ActorURI: "urn:b3lab:system", CorrelationID: uuid.New()}
}

func TestImportReadsOnlyChangedArchives(t *testing.T) {
	src := &source{published: map[string]string{
		"fca_cia_aberta_2026": "a", "dfp_cia_aberta_2025": "b", "dfp_cia_aberta_2024": "c", "itr_cia_aberta_2026": "d",
	}}
	st := &store{stamps: map[string]string{"dfp_cia_aberta_2024": "c"}} // unchanged since the last run
	uc := appfundamentals.NewImport(transactor{}, src, st, st, clock{})
	n, err := uc.Execute(context.Background(), market.ImportInput{Date: calendar.Date(2026, 12, 23), Origin: system()})
	if err != nil {
		t.Fatal(err)
	}
	// The register first, so that statements meet their companies.
	// Then the newest statements first, so that the screener works early.
	if want := []string{"fca_cia_aberta_2026", "itr_cia_aberta_2026", "dfp_cia_aberta_2025"}; !slices.Equal(src.read, want) {
		t.Errorf("read = %v, want %v", src.read, want)
	}
	if n != 1+2+2 || len(st.events) != 3 || st.events[0] != "market.fundamentals.imported" {
		t.Errorf("records = %d, events = %v", n, st.events)
	}
	if st.stamps["dfp_cia_aberta_2025"] != "b" {
		t.Errorf("stamps = %v", st.stamps)
	}
	// Nothing changed: nothing is read.
	src.read = nil
	if n, err := uc.Execute(context.Background(), market.ImportInput{Date: calendar.Date(2026, 12, 23), Origin: system()}); err != nil || n != 0 || len(src.read) != 0 {
		t.Errorf("second run = %d, %v, %v", n, err, src.read)
	}
}

func TestImportFallsBackToTheRegisterOfLastYear(t *testing.T) {
	src := &source{published: map[string]string{"fca_cia_aberta_2025": "a"}}
	st := &store{stamps: map[string]string{}}
	if _, err := appfundamentals.NewImport(transactor{}, src, st, st, clock{}).Execute(context.Background(),
		market.ImportInput{Date: calendar.Date(2026, 1, 5), Origin: system()}); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(src.read, []string{"fca_cia_aberta_2025"}) {
		t.Errorf("read = %v", src.read)
	}
}

// TestImportReadsTheWholeHistory: the open data of the CVM starts with the
// DFP of 2010 and the ITR of 2011, and only the newest register is read,
// because an old one would replace the names and tickers of today.
func TestImportReadsTheWholeHistory(t *testing.T) {
	src := &source{published: map[string]string{"fca_cia_aberta_2026": "a"}}
	st := &store{stamps: map[string]string{}}
	if _, err := appfundamentals.NewImport(transactor{}, src, st, st, clock{}).Execute(context.Background(),
		market.ImportInput{Date: calendar.Date(2026, 12, 23), Origin: system()}); err != nil {
		t.Fatal(err)
	}
	want := []string{"fca_cia_aberta_2026"}
	for y := 2026; y >= 2010; y-- {
		want = append(want, fmt.Sprintf("dfp_cia_aberta_%d", y))
		if y >= 2011 {
			want = append(want, fmt.Sprintf("itr_cia_aberta_%d", y))
		}
	}
	if !slices.Equal(src.asked, want) {
		t.Errorf("asked = %v\nwant %v", src.asked, want)
	}
}
