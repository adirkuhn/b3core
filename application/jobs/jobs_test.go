package jobs_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	app "github.com/adirkuhn/b3core/application/jobs"
	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/events"
	"github.com/adirkuhn/b3core/domain/jobs"
	"github.com/adirkuhn/b3core/domain/settings"
)

var monday = calendar.Date(2026, 12, 21)

// stored implements settings.Repository with fixed values.
type stored struct {
	settings.Repository
	values map[string]string
}

func (s stored) All(context.Context) (map[string]string, error) { return s.values, nil }

type world struct {
	jobs.Repository
	queue  []jobs.Run
	saved  []jobs.Run
	added  []jobs.Run
	refuse bool
	events []events.Event
}

func (w *world) WithTenant(ctx context.Context, _ uuid.UUID, fn func(context.Context) error) error {
	return fn(ctx)
}
func (w *world) Now() time.Time { return time.Date(2026, 12, 21, 13, 0, 0, 0, time.UTC) }
func (w *world) Record(_ context.Context, e events.Event) error {
	w.events = append(w.events, e)
	return nil
}
func (w *world) Claim(_ context.Context, _, _ time.Time) (jobs.Run, bool, error) {
	if len(w.queue) == 0 {
		return jobs.Run{}, false, nil
	}
	run := w.queue[0]
	w.queue = w.queue[1:]
	run.Attempts++
	return run, true, nil
}
func (w *world) Save(_ context.Context, run jobs.Run) error {
	w.saved = append(w.saved, run)
	return nil
}
func (w *world) Add(_ context.Context, run jobs.Run) (bool, error) {
	w.added = append(w.added, run)
	return !w.refuse, nil
}

func TestRunNext(t *testing.T) {
	var cause events.Origin
	work := map[jobs.Name]app.Work{
		jobs.Rates:         func(_ context.Context, _ time.Time, o events.Origin) (int, error) { cause = o; return 7, nil },
		jobs.DailyPrices:   func(context.Context, time.Time, events.Origin) (int, error) { return 0, errors.New("broken") },
		jobs.DelayedQuotes: func(context.Context, time.Time, events.Origin) (int, error) { panic("oops") },
		jobs.Intraday: func(context.Context, time.Time, events.Origin) (int, error) {
			return 0, fmt.Errorf("%w: set x", jobs.ErrMisconfigured)
		},
	}
	for name, tt := range map[string]struct {
		job      jobs.Name
		attempts int
		status   jobs.Status
		cause    string
		events   int
	}{
		"success":      {jobs.Rates, 0, jobs.Succeeded, "", 0},
		"failure":      {jobs.DailyPrices, 0, jobs.Waiting, "broken", 0},
		"last failure": {jobs.DailyPrices, jobs.MaxAttempts - 1, jobs.Failed, "broken", 1},
		"panic":        {jobs.DelayedQuotes, 0, jobs.Waiting, "panic: oops", 0},
		"unknown":      {"nope", 0, jobs.Waiting, "jobs: unknown job", 0},
		// Trying again cannot help until an admin changes the settings.
		"misconfigured": {jobs.Intraday, 0, jobs.Failed, "jobs: the settings do not allow the run: set x", 1},
	} {
		t.Run(name, func(t *testing.T) {
			run := jobs.NewRun(tt.job, monday, jobs.ByHand, "urn:b3lab:user:x", time.Now())
			run.Attempts = tt.attempts
			w := &world{queue: []jobs.Run{run}}
			_, found, err := app.NewRunNext(w, w, w, w, work).Execute(t.Context())
			if err != nil || !found || len(w.saved) != 1 || w.saved[0].Status != tt.status || w.saved[0].Error != tt.cause || len(w.events) != tt.events {
				t.Errorf("found = %v, %v, saved = %+v, events = %v", found, err, w.saved, w.events)
			}
			if name == "success" && (cause.ActorURI != run.RequestedBy || cause.CorrelationID != run.ID) {
				t.Errorf("origin = %+v", cause)
			}
		})
	}
	idle := &world{}
	if _, found, err := app.NewRunNext(idle, idle, idle, idle, work).Execute(t.Context()); found || err != nil {
		t.Errorf("idle: %v, %v", found, err)
	}
}

func TestInterruptedRunIsNotAFailure(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	w := &world{queue: []jobs.Run{jobs.NewRun(jobs.Rates, monday, jobs.BySchedule, "urn:b3lab:system", time.Now())}}
	work := map[jobs.Name]app.Work{jobs.Rates: func(ctx context.Context, _ time.Time, _ events.Origin) (int, error) {
		cancel()
		return 0, ctx.Err()
	}}
	// The run is given back, so that the next process continues at once.
	if _, _, err := app.NewRunNext(w, w, w, w, work).Execute(ctx); !errors.Is(err, context.Canceled) || len(w.saved) != 1 ||
		w.saved[0].Status != jobs.Waiting || w.saved[0].Attempts != 0 || w.saved[0].Error != "" {
		t.Errorf("error = %v, saved = %+v", err, w.saved)
	}
}

func TestEachJobHasItsTimeout(t *testing.T) {
	left := map[jobs.Name]time.Duration{}
	work := func(job jobs.Name) app.Work {
		return func(ctx context.Context, _ time.Time, _ events.Origin) (int, error) {
			deadline, _ := ctx.Deadline()
			left[job] = time.Until(deadline).Round(time.Minute)
			return 1, nil
		}
	}
	for _, job := range []jobs.Name{jobs.DailyPrices, jobs.YearlyPrices} {
		w := &world{queue: []jobs.Run{jobs.NewRun(job, monday, jobs.ByHistory, "urn:b3lab:system", time.Now())}}
		if _, _, err := app.NewRunNext(w, w, w, w, map[jobs.Name]app.Work{job: work(job)}).Execute(t.Context()); err != nil {
			t.Fatal(err)
		}
		if left[job] != jobs.Timeout(job) {
			t.Errorf("%s ran with %v", job, left[job])
		}
	}
}

func TestPlanRuns(t *testing.T) {
	w := &world{} // 10:00 in São Paulo, so the morning runs are due
	if err := app.NewPlanRuns(w, stored{}, w, w).Execute(t.Context()); err != nil {
		t.Fatal(err)
	}
	morning := time.Date(2026, 12, 21, 12, 30, 0, 0, time.UTC)
	if len(w.added) != 2 || w.added[0].Job != jobs.Rates || w.added[0].Trigger != jobs.BySchedule || !w.added[0].ReferenceDate.Equal(monday) ||
		!w.added[0].ScheduledFor.Equal(morning) ||
		w.added[1].Job != jobs.B3PriceReport || !w.added[1].ReferenceDate.Equal(monday.AddDate(0, 0, -3)) || !w.added[1].ScheduledFor.Equal(morning) {
		t.Errorf("added = %+v", w.added)
	}
}

func TestRequestRun(t *testing.T) {
	origin := events.Origin{ActorURI: "urn:b3lab:user:x", CorrelationID: uuid.New()}
	w := &world{}
	uc := app.NewRequestRun(w, w, w, w)
	id, err := uc.Execute(t.Context(), app.RequestRunInput{Job: jobs.Rates, Origin: origin})
	if err != nil || len(w.added) != 1 || w.added[0].ID != id || !w.added[0].ReferenceDate.Equal(monday) || w.added[0].RequestedBy != origin.ActorURI ||
		len(w.events) != 1 || w.events[0].Type != "jobs.run.requested" {
		t.Errorf("id = %v, %v, world = %+v", id, err, w)
	}
	for _, input := range []app.RequestRunInput{{Job: "nope"}, {Job: jobs.DailyPrices, Date: monday.AddDate(0, 0, -1)}} {
		if _, err := uc.Execute(t.Context(), input); !slices.ContainsFunc([]error{jobs.ErrUnknownJob, jobs.ErrInvalidDate}, func(e error) bool { return errors.Is(err, e) }) {
			t.Errorf("%+v: %v", input, err)
		}
	}
	w.refuse = true
	if _, err := uc.Execute(t.Context(), app.RequestRunInput{Job: jobs.Rates, Origin: origin}); !errors.Is(err, jobs.ErrAlreadyQueued) || len(w.events) != 1 {
		t.Errorf("queued: %v, %d events", err, len(w.events))
	}
}
