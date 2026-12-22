// Package jobs contains the use cases that plan and run jobs.
package jobs

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/adirkuhn/b3core/application"
	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/domain/jobs"
	"github.com/adirkuhn/b3core/domain/settings"
	"github.com/adirkuhn/b3core/domain/urn"
)

const (
	systemURI = urn.Prefix + "system"
	// releaseTimeout limits giving a run back while the process stops.
	releaseTimeout = 5 * time.Second
)

// Work does a job for a date and returns the number of records.
type Work func(ctx context.Context, date time.Time, origin events.Origin) (int, error)

// RunNext runs the next job that is due.
type RunNext struct {
	transactor application.Transactor
	runs       jobs.Repository
	recorder   events.Recorder
	clock      application.Clock
	work       map[jobs.Name]Work
}

// NewRunNext wires the use case.
func NewRunNext(transactor application.Transactor, runs jobs.Repository, recorder events.Recorder, clock application.Clock,
	work map[jobs.Name]Work) *RunNext {
	return &RunNext{transactor, runs, recorder, clock, work}
}

// Execute returns false when nothing is due. A failed job is part of the
// returned run. The error means that the queue itself does not work.
func (uc *RunNext) Execute(ctx context.Context) (jobs.Run, bool, error) {
	var run jobs.Run
	var found bool
	now := uc.clock.Now()
	err := uc.transactor.WithTenant(ctx, settings.SystemTenant, func(ctx context.Context) (err error) {
		run, found, err = uc.runs.Claim(ctx, now, now.Add(-jobs.StaleAfter))
		return err
	})
	if err != nil || !found {
		return jobs.Run{}, false, err
	}
	origin := events.Origin{ActorURI: run.RequestedBy, CorrelationID: run.ID}
	records, failure := uc.do(ctx, run, origin)
	if ctx.Err() != nil {
		// The process stops. The run goes back to the queue, so that the next
		// process continues at once. Should that fail, it is taken over once stale.
		run.Release(uc.clock.Now())
		stopping, cancel := context.WithTimeout(context.WithoutCancel(ctx), releaseTimeout)
		defer cancel()
		release := uc.transactor.WithTenant(stopping, settings.SystemTenant, func(ctx context.Context) error {
			return uc.runs.Save(ctx, run)
		})
		return run, false, errors.Join(ctx.Err(), release)
	}
	if failure == nil {
		run.Succeed(records, uc.clock.Now())
	} else if errors.Is(failure, jobs.ErrMisconfigured) {
		run.GiveUp(failure.Error(), uc.clock.Now())
	} else {
		run.Fail(failure.Error(), uc.clock.Now())
	}
	return run, true, uc.transactor.WithTenant(ctx, settings.SystemTenant, func(ctx context.Context) error {
		if err := uc.runs.Save(ctx, run); err != nil {
			return err
		}
		if run.Status != jobs.Failed {
			return nil
		}
		event, err := events.NewJobRunFailed(settings.SystemTenant, run.URI(), string(run.Job), run.ReferenceDate, origin, uc.clock.Now())
		if err != nil {
			return err
		}
		return uc.recorder.Record(ctx, event)
	})
}

// do turns a panic into a failure, so that one broken job cannot stop others.
func (uc *RunNext) do(ctx context.Context, run jobs.Run, origin events.Origin) (records int, err error) {
	work, ok := uc.work[run.Job]
	if !ok {
		return 0, jobs.ErrUnknownJob
	}
	ctx, cancel := context.WithTimeout(ctx, jobs.Timeout(run.Job))
	defer cancel()
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("panic: %v", p)
		}
	}()
	return work(ctx, run.ReferenceDate, origin)
}
