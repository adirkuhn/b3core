package postgres

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	appportfolio "github.com/adirkuhn/b3core/application/portfolio"
	"github.com/adirkuhn/b3core/domain/portfolio"
	"github.com/adirkuhn/b3core/internal/txctx"
)

// PortfolioRepository implements portfolio.Store.
type PortfolioRepository struct{}

var _ portfolio.Store = PortfolioRepository{}

// movementBatch keeps each insert well below the limit of parameters.
const movementBatch = 500

// CountImports implements portfolio.Store.
func (PortfolioRepository) CountImports(ctx context.Context, userID uuid.UUID) (int, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return 0, err
	}
	var n int
	if err := tx.Raw(`SELECT count(*) FROM portfolio_imports WHERE user_id = ?`, userID).Scan(&n).Error; err != nil {
		return 0, fmt.Errorf("count portfolio imports: %w", err)
	}
	return n, nil
}

// AddImport implements portfolio.Store.
func (PortfolioRepository) AddImport(ctx context.Context, tenantID uuid.UUID, i portfolio.Import) error {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return err
	}
	err = tx.Exec(`INSERT INTO portfolio_imports (id, tenant_id, user_id, kind, file_name, hash, rows, skipped, first_day, last_day, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		i.ID, tenantID, i.UserID, i.Kind, i.FileName, i.Hash, i.Rows, i.Skipped, i.FirstDay, i.LastDay, i.CreatedAt).Error
	if isUniqueViolation(err, "portfolio_imports_hash") {
		return portfolio.ErrDuplicateFile
	}
	if err != nil {
		return fmt.Errorf("add portfolio import: %w", err)
	}
	return nil
}

// AddMovements implements portfolio.Store.
func (PortfolioRepository) AddMovements(ctx context.Context, tenantID, userID, importID uuid.UUID, moves []portfolio.Keyed) (int, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return 0, err
	}
	added := 0
	for start := 0; start < len(moves); start += movementBatch {
		batch := moves[start:min(start+movementBatch, len(moves))]
		values := make([]string, len(batch))
		args := make([]any, 0, len(batch)*11)
		for i, m := range batch {
			id, err := uuid.NewV7()
			if err != nil {
				return 0, fmt.Errorf("movement id: %w", err)
			}
			values[i] = "(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)"
			args = append(args, id, tenantID, userID, importID, m.Key, m.Date, m.Ticker, m.Kind, m.Quantity, m.Price, m.Value)
		}
		result := tx.Exec(`INSERT INTO portfolio_movements (id, tenant_id, user_id, import_id, key, date, ticker, kind, quantity, price, value)
			VALUES `+strings.Join(values, ", ")+` ON CONFLICT (tenant_id, user_id, key) DO NOTHING`, args...)
		if result.Error != nil {
			return 0, fmt.Errorf("add portfolio movements: %w", result.Error)
		}
		added += int(result.RowsAffected)
	}
	return added, nil
}

// SetAdded implements portfolio.Store.
func (PortfolioRepository) SetAdded(ctx context.Context, userID, importID uuid.UUID, added int) error {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return err
	}
	if err := tx.Exec(`UPDATE portfolio_imports SET added = ? WHERE user_id = ? AND id = ?`, added, userID, importID).Error; err != nil {
		return fmt.Errorf("count added movements: %w", err)
	}
	return nil
}

type importRow struct {
	ID        uuid.UUID
	UserID    uuid.UUID
	Kind      string
	FileName  string
	Hash      string
	Rows      int
	Added     int
	Skipped   int
	FirstDay  *time.Time
	LastDay   *time.Time
	CreatedAt time.Time
}

func (r importRow) toDomain() portfolio.Import {
	return portfolio.Import{ID: r.ID, UserID: r.UserID, Kind: portfolio.FileKind(r.Kind), FileName: r.FileName, Hash: r.Hash,
		Rows: r.Rows, Added: r.Added, Skipped: r.Skipped, FirstDay: r.FirstDay, LastDay: r.LastDay, CreatedAt: r.CreatedAt}
}

const importColumns = `id, user_id, kind, file_name, hash, rows, added, skipped, first_day, last_day, created_at`

// Imports implements portfolio.Store.
func (PortfolioRepository) Imports(ctx context.Context, userID uuid.UUID, filter portfolio.Filter) ([]portfolio.Import, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return nil, err
	}
	query, args := `SELECT `+importColumns+` FROM portfolio_imports WHERE user_id = ?`, []any{userID}
	if filter.Before.Valid {
		query, args = query+` AND id < ?`, append(args, filter.Before.UUID)
	}
	var rows []importRow
	if err := tx.Raw(query+` ORDER BY id DESC LIMIT ?`, append(args, filter.Limit)...).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("list portfolio imports: %w", err)
	}
	out := make([]portfolio.Import, len(rows))
	for i, r := range rows {
		out[i] = r.toDomain()
	}
	return out, nil
}

// DeleteImport implements portfolio.Store.
func (PortfolioRepository) DeleteImport(ctx context.Context, userID, id uuid.UUID) (portfolio.Import, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return portfolio.Import{}, err
	}
	var rows []importRow
	if err := tx.Raw(`DELETE FROM portfolio_imports WHERE user_id = ? AND id = ? RETURNING `+importColumns, userID, id).
		Scan(&rows).Error; err != nil {
		return portfolio.Import{}, fmt.Errorf("delete portfolio import: %w", err)
	}
	if len(rows) == 0 {
		return portfolio.Import{}, portfolio.ErrNotFound
	}
	return rows[0].toDomain(), nil
}

type movementRow struct {
	ID       uuid.UUID
	ImportID uuid.UUID
	Date     time.Time
	Ticker   string
	Kind     string
	Quantity int64
	Price    int64
	Value    int64
}

func (r movementRow) toDomain() portfolio.Stored {
	return portfolio.Stored{ID: r.ID, ImportID: r.ImportID, Movement: portfolio.Movement{Date: r.Date, Ticker: r.Ticker,
		Kind: portfolio.Kind(r.Kind), Quantity: r.Quantity, Price: portfolio.Price(r.Price), Value: portfolio.Money(r.Value)}}
}

const movementColumns = `id, import_id, date, ticker, kind, quantity, price, value`

// AllMovements implements portfolio.Store.
func (PortfolioRepository) AllMovements(ctx context.Context, userID uuid.UUID) ([]portfolio.Stored, error) {
	return movements(ctx, `SELECT `+movementColumns+` FROM portfolio_movements WHERE user_id = ? ORDER BY date, id`, userID)
}

// Movements implements portfolio.Store.
func (PortfolioRepository) Movements(ctx context.Context, userID uuid.UUID, ticker string, filter portfolio.Filter) ([]portfolio.Stored, error) {
	query, args := `SELECT `+movementColumns+` FROM portfolio_movements WHERE user_id = ? AND ticker = ?`, []any{userID, ticker}
	if filter.Before.Valid {
		query, args = query+` AND id < ?`, append(args, filter.Before.UUID)
	}
	return movements(ctx, query+` ORDER BY id DESC LIMIT ?`, append(args, filter.Limit)...)
}

func movements(ctx context.Context, query string, args ...any) ([]portfolio.Stored, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return nil, err
	}
	var rows []movementRow
	if err := tx.Raw(query, args...).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("list portfolio movements: %w", err)
	}
	out := make([]portfolio.Stored, len(rows))
	for i, r := range rows {
		out[i] = r.toDomain()
	}
	return out, nil
}

// ShareCloses implements appportfolio.Closes with the last stored closes.
func (MarketRepository) ShareCloses(ctx context.Context, tickers []string) (map[string]appportfolio.Close, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return nil, err
	}
	var rows []struct {
		Ticker string
		Date   time.Time
		Close  float64
	}
	if err := tx.Raw(`SELECT DISTINCT ON (ticker) ticker, date, close FROM daily_bars WHERE ticker IN ? ORDER BY ticker, date DESC`,
		tickers).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("last closes of shares: %w", err)
	}
	out := map[string]appportfolio.Close{}
	for _, r := range rows {
		if price, ok := portfolio.PriceOf(r.Close); ok {
			out[r.Ticker] = appportfolio.Close{Price: price, Day: r.Date}
		}
	}
	return out, nil
}

var _ appportfolio.Closes = MarketRepository{}
