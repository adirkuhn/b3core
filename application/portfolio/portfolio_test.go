package portfolio_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	appportfolio "github.com/adirkuhn/b3core/application/portfolio"
	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/domain/identity"
	"github.com/adirkuhn/b3core/domain/portfolio"
)

type inTenant struct{}

type transactor struct{}

func (transactor) WithTenant(ctx context.Context, _ uuid.UUID, fn func(ctx context.Context) error) error {
	return fn(context.WithValue(ctx, inTenant{}, true))
}

type clock struct{}

func (clock) Now() time.Time { return calendar.Date(2026, 12, 23).Add(12 * time.Hour) }

type recorder struct{ types []string }

func (r *recorder) Record(ctx context.Context, e events.Event) error {
	if ctx.Value(inTenant{}) == nil {
		return errors.New("events are recorded in the transaction")
	}
	r.types = append(r.types, e.Type)
	return nil
}

type reader struct{ export portfolio.Export }

func (r reader) Read(content []byte) (portfolio.Export, error) {
	if string(content) == "junk" {
		return portfolio.Export{}, portfolio.ErrUnknownFile
	}
	return r.export, nil
}

type store struct {
	portfolio.Store
	imports []portfolio.Import
	moves   []portfolio.Stored
	keys    map[string]bool
}

func (s *store) AddImport(ctx context.Context, _ uuid.UUID, i portfolio.Import) error {
	if ctx.Value(inTenant{}) == nil {
		return errors.New("imports are added in a tenant transaction")
	}
	for _, other := range s.imports {
		if other.Hash == i.Hash {
			return portfolio.ErrDuplicateFile
		}
	}
	s.imports = append(s.imports, i)
	return nil
}

func (s *store) AddMovements(_ context.Context, _, _, importID uuid.UUID, moves []portfolio.Keyed) (int, error) {
	if s.keys == nil {
		s.keys = map[string]bool{}
	}
	added := 0
	for _, m := range moves {
		if !s.keys[m.Key] {
			s.keys[m.Key] = true
			s.moves = append(s.moves, portfolio.Stored{ID: uuid.New(), ImportID: importID, Movement: m.Movement})
			added++
		}
	}
	return added, nil
}

func (s *store) SetAdded(_ context.Context, _, id uuid.UUID, added int) error {
	for i := range s.imports {
		if s.imports[i].ID == id {
			s.imports[i].Added = added
		}
	}
	return nil
}

func (s *store) AllMovements(context.Context, uuid.UUID) ([]portfolio.Stored, error) {
	return s.moves, nil
}

type closes struct{}

func (closes) ShareCloses(ctx context.Context, tickers []string) (map[string]appportfolio.Close, error) {
	if ctx.Value(inTenant{}) == nil {
		return nil, errors.New("closes are read in a tenant transaction")
	}
	return map[string]appportfolio.Close{"ABCD4": {Price: 120_000, Day: calendar.Date(2026, 12, 22)}}, nil
}

func buys(days ...int) portfolio.Export {
	e := portfolio.Export{Kind: portfolio.Trades, Skipped: []portfolio.Skipped{{Row: 9, Reason: portfolio.NotAShare}}}
	for i, d := range days {
		e.Lines = append(e.Lines, portfolio.Line{Row: i + 2, Movement: portfolio.Movement{Date: calendar.Date(2026, 1, d), Ticker: "ABCD4",
			Kind: portfolio.Buy, Quantity: 100, Price: 100_000}})
	}
	return e
}

func TestImportAddsOnlyWhatIsNew(t *testing.T) {
	user := identity.Identity{TenantID: uuid.New(), UserID: uuid.New()}
	origin := events.Origin{ActorURI: identity.URI(user.UserID), CorrelationID: uuid.New()}
	s, r := &store{}, &recorder{}
	deps := appportfolio.Deps{Transactor: transactor{}, Store: s, Recorder: r, Clock: clock{}}
	first, err := appportfolio.NewImportFile(deps, reader{buys(5, 6)}).Execute(context.Background(),
		appportfolio.ImportInput{User: user, FileName: "negociacao.xlsx", Content: []byte("a"), Origin: origin})
	if err != nil || first.Added != 2 || first.Rows != 3 || first.Skipped != 1 || first.Kind != portfolio.Trades ||
		!first.FirstDay.Equal(calendar.Date(2026, 1, 5)) || !first.LastDay.Equal(calendar.Date(2026, 1, 6)) || len(first.SkippedRows) != 1 {
		t.Fatalf("first = %+v, %v", first, err)
	}
	// An overlapping file adds only the 7th.
	second, err := appportfolio.NewImportFile(deps, reader{buys(5, 6, 7)}).Execute(context.Background(),
		appportfolio.ImportInput{User: user, FileName: "negociacao (1).xlsx", Content: []byte("b"), Origin: origin})
	if err != nil || second.Added != 1 {
		t.Fatalf("second = %+v, %v", second, err)
	}
	if _, err := appportfolio.NewImportFile(deps, reader{buys(5)}).Execute(context.Background(),
		appportfolio.ImportInput{User: user, FileName: "x.xlsx", Content: []byte("a"), Origin: origin}); !errors.Is(err, portfolio.ErrDuplicateFile) {
		t.Errorf("same file again: %v", err)
	}
	if _, err := appportfolio.NewImportFile(deps, reader{}).Execute(context.Background(),
		appportfolio.ImportInput{User: user, FileName: "x.xlsx", Content: []byte("junk"), Origin: origin}); !errors.Is(err, portfolio.ErrUnknownFile) {
		t.Errorf("junk: %v", err)
	}
	if len(r.types) != 2 || r.types[0] != "portfolio.import.completed" {
		t.Errorf("events = %v", r.types)
	}

	got, err := appportfolio.NewBrowse(transactor{}, s, closes{}).Consolidated(context.Background(), user)
	if err != nil || len(got) != 1 || got[0].Quantity != 300 || got[0].Last == nil || got[0].Last.Price != 120_000 {
		t.Fatalf("consolidated = %+v, %v", got, err)
	}
	// 300 × (12 − 10) = 600 open.
	if v, ok := got[0].Open(); !ok || v != 6_000_000 {
		t.Errorf("open = %v, %v", v, ok)
	}
}

func (s *store) CountImports(context.Context, uuid.UUID) (int, error) { return len(s.imports), nil }

func TestImportsHaveALimit(t *testing.T) {
	s := &store{}
	for range appportfolio.MaxImports {
		s.imports = append(s.imports, portfolio.Import{Hash: uuid.NewString()})
	}
	deps := appportfolio.Deps{Transactor: transactor{}, Store: s, Recorder: &recorder{}, Clock: clock{}}
	_, err := appportfolio.NewImportFile(deps, reader{buys(5)}).Execute(context.Background(),
		appportfolio.ImportInput{User: identity.Identity{TenantID: uuid.New(), UserID: uuid.New()}, FileName: "x.xlsx", Content: []byte("a")})
	if !errors.Is(err, portfolio.ErrTooManyImports) {
		t.Errorf("err = %v", err)
	}
}
