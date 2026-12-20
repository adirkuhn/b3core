package jobs

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/application"
	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/domain/jobs"
	"github.com/adirkuhn/b3core/domain/settings"
)

// RequestRunInput names the job and the day. A zero date means today.
type RequestRunInput struct {
	Job    jobs.Name
	Date   time.Time
	Origin events.Origin
}

// RequestRun lets a platform admin run a job out of schedule.
type RequestRun struct {
	transactor application.Transactor
	runs       jobs.Repository
	recorder   events.Recorder
	clock      application.Clock
}

// NewRequestRun wires the use case.
func NewRequestRun(transactor application.Transactor, runs jobs.Repository, recorder events.Recorder, clock application.Clock) *RequestRun {
	return &RequestRun{transactor, runs, recorder, clock}
}

// Execute returns the ID of the run, or ErrUnknownJob, ErrInvalidDate or
// ErrAlreadyQueued.
func (uc *RequestRun) Execute(ctx context.Context, input RequestRunInput) (uuid.UUID, error) {
	now := uc.clock.Now()
	today := calendar.Today(now)
	if input.Date.IsZero() {
		input.Date = today
	}
	if err := jobs.CheckDate(input.Job, input.Date, today); err != nil {
		return uuid.Nil, err
	}
	run := jobs.NewRun(input.Job, input.Date, jobs.ByHand, input.Origin.ActorURI, now)
	event, err := events.NewJobRunRequested(settings.SystemTenant, run.URI(), string(run.Job), run.ReferenceDate, input.Origin, now)
	if err != nil {
		return uuid.Nil, err
	}
	return run.ID, uc.transactor.WithTenant(ctx, settings.SystemTenant, func(ctx context.Context) error {
		added, err := uc.runs.Add(ctx, run)
		if err != nil {
			return err
		}
		if !added {
			return jobs.ErrAlreadyQueued
		}
		return uc.recorder.Record(ctx, event)
	})
}
