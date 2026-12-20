package jobs

import (
	"context"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/application"
	"github.com/adirkuhn/b3core/domain/jobs"
	"github.com/adirkuhn/b3core/domain/settings"
)

// JobState is a job with its last run, if any.
type JobState struct {
	jobs.Definition
	LastRun *jobs.Run
}

// ListJobs shows what the jobs did.
type ListJobs struct {
	transactor application.Transactor
	runs       jobs.Repository
}

// NewListJobs wires the use case.
func NewListJobs(transactor application.Transactor, runs jobs.Repository) *ListJobs {
	return &ListJobs{transactor, runs}
}

// Jobs returns all jobs.
func (uc *ListJobs) Jobs(ctx context.Context) ([]JobState, error) {
	var states []JobState
	err := uc.transactor.WithTenant(ctx, settings.SystemTenant, func(ctx context.Context) error {
		for _, d := range jobs.Definitions() {
			last, err := uc.runs.Latest(ctx, d.Name, uuid.NullUUID{}, 1)
			if err != nil {
				return err
			}
			state := JobState{Definition: d}
			if len(last) > 0 {
				state.LastRun = &last[0]
			}
			states = append(states, state)
		}
		return nil
	})
	return states, err
}

// Runs returns the runs of a job before the given one, newest first.
func (uc *ListJobs) Runs(ctx context.Context, job jobs.Name, before uuid.NullUUID, limit int) ([]jobs.Run, error) {
	if !jobs.Exists(job) {
		return nil, jobs.ErrUnknownJob
	}
	var runs []jobs.Run
	err := uc.transactor.WithTenant(ctx, settings.SystemTenant, func(ctx context.Context) (err error) {
		runs, err = uc.runs.Latest(ctx, job, before, limit)
		return err
	})
	return runs, err
}
