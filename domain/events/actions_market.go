package events

import (
	"time"

	"github.com/google/uuid"

	"github.com/adirkuhn/b3core/domain/urn"
)

// DailyPricesPayload summarises an import.
type DailyPricesPayload struct {
	Date    string `json:"date" doc:"The session, as YYYY-MM-DD"`
	Assets  int    `json:"assets" doc:"Number of equities"`
	Options int    `json:"options" doc:"Number of options"`
}

// B3FilePayload summarises the import of a file of B3.
type B3FilePayload struct {
	File     string `json:"file" doc:"Code of the file, such as PE"`
	Date     string `json:"date" doc:"The session, as YYYY-MM-DD"`
	Records  int    `json:"records" doc:"Number of records stored"`
	Versions int    `json:"versions" doc:"Number of versions that B3 published and that were merged"`
}

// IntradayPayload summarises the import of the candles of a session.
type IntradayPayload struct {
	Date    string `json:"date" doc:"The session, as YYYY-MM-DD"`
	Assets  int    `json:"assets" doc:"Number of assets whose candles were stored"`
	Skipped int    `json:"skipped" doc:"Number of traded assets left out, because their trades do not add up to the daily bar"`
}

// RatesPayload summarises an import.
type RatesPayload struct {
	From  string `json:"from" doc:"First day of the period, as YYYY-MM-DD"`
	To    string `json:"to" doc:"Last day of the period, as YYYY-MM-DD"`
	Count int    `json:"count" doc:"Number of days with a rate"`
}

// FundamentalsPayload summarises an archive of the CVM.
type FundamentalsPayload struct {
	Archive string `json:"archive" doc:"Name of the archive, such as dfp_cia_aberta_2025"`
	Count   int    `json:"count" doc:"Number of companies, periods and share counts stored"`
}

// QuotesPayload summarises an update.
type QuotesPayload struct {
	Count int `json:"count" doc:"Number of assets with a new price"`
	Today int `json:"today" doc:"Number of assets with the prices of today by the minute"`
}

// JobRunPayload identifies a run of a job.
type JobRunPayload struct {
	Job           string `json:"job" doc:"The name of the job"`
	ReferenceDate string `json:"reference_date" doc:"The day that the job is about, as YYYY-MM-DD"`
}

// TypeQuotesUpdated is the type that the check of the entries during the
// session consumes.
const TypeQuotesUpdated = "market.delayed_quotes.updated"

var (
	dailyPricesImported = define(Definition{
		Type: "market.daily_prices.imported", SchemaVersion: 1,
		Description: "The prices of one session were stored.", Payload: DailyPricesPayload{},
	})
	ratesImported = define(Definition{
		Type: "market.rates.imported", SchemaVersion: 1,
		Description: "Risk-free rates were stored.", Payload: RatesPayload{},
	})
	fundamentalsImported = define(Definition{
		Type: "market.fundamentals.imported", SchemaVersion: 1,
		Description: "Statements or the register of listed companies were stored from the open data of the CVM.", Payload: FundamentalsPayload{},
	})
	quotesUpdated = define(Definition{
		Type: TypeQuotesUpdated, SchemaVersion: 1,
		Description: "Delayed quotes were stored.", Payload: QuotesPayload{},
	})
	b3FileImported = define(Definition{
		Type: "market.b3_file.imported", SchemaVersion: 1,
		Description: "A file of B3 was imported for a session.", Payload: B3FilePayload{},
	})
	intradayImported = define(Definition{
		Type: "market.intraday_bars.imported", SchemaVersion: 1,
		Description: "The candles of five minutes of a session were stored.", Payload: IntradayPayload{},
	})
	jobRunRequested = define(Definition{
		Type: "jobs.run.requested", SchemaVersion: 1,
		Description: "A platform admin asked to run a job.", Payload: JobRunPayload{},
	})
	jobRunFailed = define(Definition{
		Type: "jobs.run.failed", SchemaVersion: 1,
		Description: "A job gave up after its last attempt.", Payload: JobRunPayload{},
	})
)

func sessionURI(date time.Time) string { return urn.Prefix + "session:" + date.Format(time.DateOnly) }

// NewDailyPricesImported reports the import of a session.
func NewDailyPricesImported(tenantID uuid.UUID, date time.Time, assets, options int, origin Origin, at time.Time) (Event, error) {
	return newEvent(dailyPricesImported, tenantID, sessionURI(date), origin, at,
		DailyPricesPayload{Date: date.Format(time.DateOnly), Assets: assets, Options: options})
}

// NewB3FileImported reports the import of a file of B3. Records counts what
// was stored and versions what B3 published.
func NewB3FileImported(tenantID uuid.UUID, file string, date time.Time, records, versions int, origin Origin, at time.Time) (Event, error) {
	return newEvent(b3FileImported, tenantID, urn.Prefix+"b3-file:"+file, origin, at,
		B3FilePayload{File: file, Date: date.Format(time.DateOnly), Records: records, Versions: versions})
}

// NewIntradayImported reports the import of the candles of a session.
func NewIntradayImported(tenantID uuid.UUID, date time.Time, assets, skipped int, origin Origin, at time.Time) (Event, error) {
	return newEvent(intradayImported, tenantID, sessionURI(date), origin, at,
		IntradayPayload{Date: date.Format(time.DateOnly), Assets: assets, Skipped: skipped})
}

// NewRatesImported reports the import of risk-free rates.
func NewRatesImported(tenantID uuid.UUID, from, to time.Time, count int, origin Origin, at time.Time) (Event, error) {
	return newEvent(ratesImported, tenantID, sessionURI(to), origin, at,
		RatesPayload{From: from.Format(time.DateOnly), To: to.Format(time.DateOnly), Count: count})
}

// NewFundamentalsImported reports an archive of the CVM.
func NewFundamentalsImported(tenantID uuid.UUID, archive string, count int, origin Origin, at time.Time) (Event, error) {
	return newEvent(fundamentalsImported, tenantID, urn.Prefix+"cvm-archive:"+archive, origin, at, FundamentalsPayload{Archive: archive, Count: count})
}

// NewQuotesUpdated reports new delayed quotes.
func NewQuotesUpdated(tenantID uuid.UUID, date time.Time, count, today int, origin Origin, at time.Time) (Event, error) {
	return newEvent(quotesUpdated, tenantID, sessionURI(date), origin, at, QuotesPayload{Count: count, Today: today})
}

// NewJobRunRequested reports a manual trigger.
func NewJobRunRequested(tenantID uuid.UUID, uri, job string, date time.Time, origin Origin, at time.Time) (Event, error) {
	return newEvent(jobRunRequested, tenantID, uri, origin, at, JobRunPayload{Job: job, ReferenceDate: date.Format(time.DateOnly)})
}

// NewJobRunFailed reports that a job gave up.
func NewJobRunFailed(tenantID uuid.UUID, uri, job string, date time.Time, origin Origin, at time.Time) (Event, error) {
	return newEvent(jobRunFailed, tenantID, uri, origin, at, JobRunPayload{Job: job, ReferenceDate: date.Format(time.DateOnly)})
}
