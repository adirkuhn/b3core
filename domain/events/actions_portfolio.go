package events

import (
	"time"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/domain/urn"
)

// PortfolioImportPayload summarises an imported file. The name and the
// movements stay out: they are the user's own.
type PortfolioImportPayload struct {
	ImportID uuid.UUID `json:"import_id" doc:"The import"`
	Kind     string    `json:"kind" doc:"Which export of the investor area: trades or movements"`
	Rows     int       `json:"rows" doc:"Number of rows read"`
	Added    int       `json:"added" doc:"Number of movements that were new"`
	Skipped  int       `json:"skipped" doc:"Number of rows left out"`
}

var (
	portfolioImportCompleted = define(Definition{
		Type: "portfolio.import.completed", SchemaVersion: 1,
		Description: "A user imported an export of the investor area of B3.", Payload: PortfolioImportPayload{},
	})
	portfolioImportDeleted = define(Definition{
		Type: "portfolio.import.deleted", SchemaVersion: 1,
		Description: "A user deleted an import with the movements it added.", Payload: PortfolioImportPayload{},
	})
)

// NewPortfolioImportCompleted reports an imported file.
func NewPortfolioImportCompleted(tenantID uuid.UUID, p PortfolioImportPayload, origin Origin, at time.Time) (Event, error) {
	return newEvent(portfolioImportCompleted, tenantID, urn.New("portfolio-import", p.ImportID), origin, at, p)
}

// NewPortfolioImportDeleted reports a deleted import.
func NewPortfolioImportDeleted(tenantID uuid.UUID, p PortfolioImportPayload, origin Origin, at time.Time) (Event, error) {
	return newEvent(portfolioImportDeleted, tenantID, urn.New("portfolio-import", p.ImportID), origin, at, p)
}
