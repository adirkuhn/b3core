package postgres

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/domain/jobs"
	"github.com/adirkuhn/b3core/internal/txctx"
)

// JobRepository implements jobs.Repository.
type JobRepository struct{}

var _ jobs.Repository = JobRepository{}

const jobColumns = `id, job, reference_date, scheduled_for, trigger, requested_by, status, attempts, run_after,
	started_at, finished_at, records, coalesce(error, '') AS error, created_at`

// Add implements jobs.Repository.
func (JobRepository) Add(ctx context.Context, run jobs.Run) (bool, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return false, err
	}
	added := tx.Exec(`INSERT INTO job_runs (id, job, reference_date, scheduled_for, trigger, requested_by, run_after, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT DO NOTHING`,
		run.ID, run.Job, run.ReferenceDate, run.ScheduledFor, run.Trigger, run.RequestedBy, run.RunAfter, run.CreatedAt)
	if added.Error != nil {
		return false, fmt.Errorf("add job run: %w", added.Error)
	}
	return added.RowsAffected == 1, nil
}

// historyOrder is the order of the jobs that import the history. A job
// missing here comes last.
var historyOrder = "{" + strings.Join([]string{string(jobs.Rates), string(jobs.DailyPrices), string(jobs.YearlyPrices),
	string(jobs.B3Premiums), string(jobs.B3PriceReport), string(jobs.Intraday)}, ",") + "}"

// Claim implements jobs.Repository. The import of old sessions waits until
// nothing else is due. Within it come the rates, which value the options,
// then all prices, then the option files and intraday bars, each newest
// first: the latest close matters most, and a session needs no other one.
func (JobRepository) Claim(ctx context.Context, now, stale time.Time) (jobs.Run, bool, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return jobs.Run{}, false, err
	}
	var run jobs.Run
	claimed := tx.Raw(`UPDATE job_runs SET status = 'running', attempts = attempts + 1, started_at = ?
		WHERE id = (
			SELECT id FROM job_runs
			WHERE status = 'waiting' AND run_after <= ? OR status = 'running' AND started_at < ?
			ORDER BY trigger = 'history',
				CASE WHEN trigger = 'history' THEN array_position(?::text[], job) END,
				CASE WHEN trigger = 'history' THEN reference_date END DESC,
				reference_date, id
			LIMIT 1 FOR UPDATE SKIP LOCKED)
		RETURNING `+jobColumns, now, now, stale, historyOrder).Scan(&run)
	if claimed.Error != nil {
		return jobs.Run{}, false, fmt.Errorf("claim job run: %w", claimed.Error)
	}
	return run, claimed.RowsAffected == 1, nil
}

// Save implements jobs.Repository.
func (JobRepository) Save(ctx context.Context, run jobs.Run) error {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return err
	}
	err = tx.Exec(`UPDATE job_runs SET status = ?, attempts = ?, run_after = ?, started_at = ?, finished_at = ?, records = ?,
		error = NULLIF(left(?, 2000), '') WHERE id = ?`,
		run.Status, run.Attempts, run.RunAfter, run.StartedAt, run.FinishedAt, run.Records, run.Error, run.ID).Error
	if err != nil {
		return fmt.Errorf("save job run: %w", err)
	}
	return nil
}

// Done implements jobs.Repository.
func (JobRepository) Done(ctx context.Context, job jobs.Name, from time.Time) ([]time.Time, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return nil, err
	}
	var dates []time.Time
	err = tx.Raw(`SELECT DISTINCT reference_date FROM job_runs WHERE job = ? AND status = 'succeeded' AND reference_date >= ?
		ORDER BY reference_date`, job, from).Scan(&dates).Error
	if err != nil {
		return nil, fmt.Errorf("done job runs: %w", err)
	}
	return dates, nil
}

// Latest implements jobs.Repository.
func (JobRepository) Latest(ctx context.Context, job jobs.Name, before uuid.NullUUID, limit int) ([]jobs.Run, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return nil, err
	}
	var runs []jobs.Run
	query := tx.Table("job_runs").Select(jobColumns).Where("job = ?", job).Order("id DESC").Limit(limit)
	if before.Valid {
		query = query.Where("id < ?", before.UUID)
	}
	return runs, query.Scan(&runs).Error
}
