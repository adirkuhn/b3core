// Package jobs describes the recurring work of the platform.
package jobs

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/domain/calendar"
	"github.com/adirkuhn/b3core/domain/urn"
)

var (
	// ErrUnknownJob means that no such job exists.
	ErrUnknownJob = errors.New("jobs: unknown job")
	// ErrInvalidDate means that the job cannot run for this date.
	ErrInvalidDate = errors.New("jobs: invalid date")
	// ErrMisconfigured means that the settings do not allow the run, so
	// trying again cannot help until an admin changes them.
	ErrMisconfigured = errors.New("jobs: the settings do not allow the run")
	// ErrAlreadyQueued means that the same work is waiting or running.
	ErrAlreadyQueued = errors.New("jobs: already queued")
)

// Name identifies a job.
type Name string

// The jobs.
const (
	Rates         Name = "rates"
	DailyPrices   Name = "daily_prices"
	YearlyPrices  Name = "yearly_prices"
	DelayedQuotes Name = "delayed_quotes"
	History       Name = "history"
	Scenarios     Name = "scenarios"
	B3Premiums    Name = "b3_pe"
	B3PriceReport Name = "b3_pr"
	Intraday      Name = "intraday_prices"
	Fundamentals  Name = "fundamentals"
	Signals       Name = "signals"
	Watch         Name = "watch"
	SwingIdeas    Name = "swing_ideas"
)

// Definition describes a job.
type Definition struct {
	Name        Name
	Description string
}

// Definitions returns all jobs.
func Definitions() []Definition {
	return []Definition{
		{Rates, "Selic and CDI of the last 30 days from the Central Bank"},
		{DailyPrices, "Prices of all equities and options of one session from B3"},
		{YearlyPrices, "Prices of the missing sessions of one year from the annual file of B3, for the history before the daily files"},
		{DelayedQuotes, "Delayed prices of the current session from B3"},
		{History, "Rates, prices and files of B3 from a date until today, where they are missing"},
		{Scenarios, "What the engine would have suggested after past sessions, and how it ended"},
		{B3Premiums, "Reference premium and volatility of equity options from B3 (PE)"},
		{B3PriceReport, "Open interest and best offers of options from the price report of B3 (PR)"},
		{Fundamentals, "Register and statements of listed companies from the open data of the CVM, for the screener; archives that did not change are skipped"},
		{Signals, "Early breakouts of the RSI in every liquid share after a session, which the alerts tell users about"},
		{SwingIdeas, "Ideas of swing trades in every share after a session, with how often plans like them worked in about two years"},
		{Watch, "Tells the workers that the signals and the ideas of a session are made, so they check the watchlists"},
		{Intraday, "Candles of five minutes of one session from the trades of B3, which stay online for about 20 sessions"},
	}
}

// Status is the state of a run.
type Status string

// The states.
const (
	Waiting   Status = "waiting"
	Running   Status = "running"
	Succeeded Status = "succeeded"
	Failed    Status = "failed"
)

// Trigger tells why a run exists.
type Trigger string

// The triggers.
const (
	BySchedule Trigger = "schedule"
	ByHand     Trigger = "manual"
	ByHistory  Trigger = "history"
)

// MaxAttempts is how often a run is tried before it fails.
const MaxAttempts = 5

// MaxErrorLength is the number of characters that are kept of an error.
const MaxErrorLength = 2000

const retryStep = 15 * time.Minute

// StaleAfter is how long a run is left alone before another process takes it
// over, because its own has died. It is longer than any timeout.
const StaleAfter = 75 * time.Minute

// Timeout limits one attempt of a job.
func Timeout(job Name) time.Duration {
	switch job {
	case YearlyPrices:
		return time.Hour // a year with its options
	case Fundamentals:
		// The first run reads every archive since 2010, about 600 MB. Each is
		// saved on its own, so a retry goes on where the last attempt stopped.
		return time.Hour
	}
	return 10 * time.Minute
}

// Run is one execution of a job for a date.
type Run struct {
	ID            uuid.UUID
	Job           Name
	ReferenceDate time.Time
	ScheduledFor  time.Time
	Trigger       Trigger
	RequestedBy   string
	Status        Status
	Attempts      int
	RunAfter      time.Time
	StartedAt     *time.Time
	FinishedAt    *time.Time
	Records       *int
	Error         string
	CreatedAt     time.Time
}

// NewRun returns a run that can start at once.
func NewRun(job Name, date time.Time, trigger Trigger, requestedBy string, at time.Time) Run {
	return Run{ID: uuid.Must(uuid.NewV7()), Job: job, ReferenceDate: date, ScheduledFor: at, Trigger: trigger,
		RequestedBy: requestedBy, Status: Waiting, RunAfter: at, CreatedAt: at}
}

// URI returns the canonical URI of the run.
func (r Run) URI() string { return urn.New("job_run", r.ID) }

// Succeed records the result.
func (r *Run) Succeed(records int, at time.Time) {
	r.Status, r.Records, r.FinishedAt, r.Error = Succeeded, &records, &at, ""
}

// Fail plans another attempt, later each time, or gives up. A source often
// publishes late, so the same wait suits all failures.
func (r *Run) Fail(cause string, at time.Time) {
	if text := []rune(cause); len(text) > MaxErrorLength {
		cause = string(text[:MaxErrorLength])
	}
	r.Error = cause
	if r.Attempts < MaxAttempts {
		r.Status, r.RunAfter = Waiting, at.Add(time.Duration(r.Attempts)*retryStep)
		return
	}
	r.Status, r.FinishedAt = Failed, &at
}

// GiveUp fails the run without another attempt.
func (r *Run) GiveUp(cause string, at time.Time) {
	r.Attempts = MaxAttempts
	r.Fail(cause, at)
}

// FirstSession is the first session that the history imports. Before 1998
// B3 named assets in a form that no ticker of today continues.
var FirstSession = calendar.Date(1998, time.January, 2)

// MaxHistoryYears bounds the settings of the history, which never starts
// before FirstSession.
const MaxHistoryYears = 100

// HistoryStart returns the first day of a history of some years.
func HistoryStart(today time.Time, years int) time.Time {
	if start := today.AddDate(-years, 0, 0); start.After(FirstSession) {
		return start
	}
	return FirstSession
}

// Release gives a run back when its process stops, so that the next one
// continues at once. The attempt does not count.
func (r *Run) Release(at time.Time) {
	r.Status, r.RunAfter, r.StartedAt = Waiting, at, nil
	if r.Attempts > 0 {
		r.Attempts--
	}
}

// CheckDate returns ErrInvalidDate when the job cannot run for the date.
func CheckDate(job Name, date, today time.Time) error {
	valid := !date.After(today)
	switch job {
	case DailyPrices, B3Premiums, B3PriceReport, Intraday, Watch, SwingIdeas:
		valid = valid && calendar.IsSession(date)
	case DelayedQuotes:
		valid = date.Equal(today)
	case History:
		valid = date.Before(today) && !date.Before(FirstSession)
	case YearlyPrices:
		// A year is read once it is over, and stands for its first day.
		valid = date.Month() == time.January && date.Day() == 1 && date.Year() >= FirstSession.Year() && date.Year() < today.Year()
	case Fundamentals:
		// The import reads the year of the date and the ones before it, so a
		// date before last year fills nothing the screener uses.
		valid = valid && date.Year() >= today.Year()-1
	case Rates, Scenarios:
	default:
		return ErrUnknownJob
	}
	if !valid {
		return ErrInvalidDate
	}
	return nil
}

// Repository stores runs in the active transaction.
type Repository interface {
	// Add returns false when the slot is taken or the same work is queued.
	Add(ctx context.Context, run Run) (bool, error)
	// Claim marks the next due run as running. A run that started before stale
	// is taken over, because its process has died.
	Claim(ctx context.Context, now, stale time.Time) (Run, bool, error)
	Save(ctx context.Context, run Run) error
	// Latest returns the last runs of a job, newest first. The cursor is the ID
	// of the last run already seen, or nil.
	Latest(ctx context.Context, job Name, before uuid.NullUUID, limit int) ([]Run, error)
	// Done returns the dates from a date on for which a job has succeeded.
	Done(ctx context.Context, job Name, from time.Time) ([]time.Time, error)
}

// Exists reports whether a job is defined.
func Exists(name Name) bool {
	return slices.ContainsFunc(Definitions(), func(d Definition) bool { return d.Name == name })
}
