package jobs

import (
	"context"

	"github.com/adirkuhn/b3core/application"
	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/jobs"
	"github.com/adirkuhn/b3core/domain/settings"
)

// PlanRuns adds the runs that are due according to the settings.
type PlanRuns struct {
	transactor application.Transactor
	settings   settings.Repository
	runs       jobs.Repository
	clock      application.Clock
}

// NewPlanRuns wires the use case.
func NewPlanRuns(transactor application.Transactor, settings settings.Repository, runs jobs.Repository, clock application.Clock) *PlanRuns {
	return &PlanRuns{transactor, settings, runs, clock}
}

// Execute may be called at any time and by several processes.
func (uc *PlanRuns) Execute(ctx context.Context) error {
	return uc.transactor.WithTenant(ctx, settings.SystemTenant, func(ctx context.Context) error {
		values, err := uc.settings.All(ctx)
		if err != nil {
			return err
		}
		now := uc.clock.Now()
		for _, slot := range settings.Values(values).Schedule().Due(calendar.Local(now)) {
			run := jobs.NewRun(slot.Job, slot.Date, jobs.BySchedule, systemURI, now)
			run.ScheduledFor = slot.At
			if _, err := uc.runs.Add(ctx, run); err != nil {
				return err
			}
		}
		return nil
	})
}
