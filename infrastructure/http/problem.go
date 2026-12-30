package httpapi

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	app "github.com/adirkuhn/b3core/application/observability"
	"github.com/adirkuhn/b3core/domain/alerts"
	"github.com/adirkuhn/b3core/domain/fundamentals"
	"github.com/adirkuhn/b3core/domain/identity"
	"github.com/adirkuhn/b3core/domain/jobs"
	"github.com/adirkuhn/b3core/domain/journal"
	"github.com/adirkuhn/b3core/domain/market"
	"github.com/adirkuhn/b3core/domain/observability"
	"github.com/adirkuhn/b3core/domain/portfolio"
	"github.com/adirkuhn/b3core/domain/realtime"
	"github.com/adirkuhn/b3core/domain/settings"
	"github.com/adirkuhn/b3core/domain/strategy"
	"github.com/adirkuhn/b3core/domain/tenancy"
	"github.com/adirkuhn/b3core/domain/watch"
)

// problem is the body of every error response, based on RFC 9457. It never
// contains the cause, which is only logged.
type problem struct {
	Type      string       `json:"type"`
	Title     string       `json:"title"`
	Status    int          `json:"status"`
	Code      string       `json:"code"`
	RequestID string       `json:"request_id"`
	Errors    []fieldError `json:"errors,omitempty"`
}

type fieldError struct {
	Field string `json:"field"`
	Code  string `json:"code"`
}

// abort ends the request with a problem. Clients branch on the code.
func abort(c *gin.Context, status int, code string, fields ...fieldError) {
	c.Header("Content-Type", "application/problem+json")
	c.AbortWithStatusJSON(status, problem{
		Type:      "about:blank",
		Title:     http.StatusText(status),
		Status:    status,
		Code:      code,
		RequestID: requestID(c),
		Errors:    fields,
	})
}

// expected lists the errors that a client can act on.
var expected = []struct {
	err    error
	status int
	code   string
	fields []fieldError
}{
	{identity.ErrNotAuthenticated, http.StatusUnauthorized, "NOT_AUTHENTICATED", nil},
	{identity.ErrInvalidCredentials, http.StatusUnauthorized, "INVALID_CREDENTIALS", nil},
	{identity.ErrTooManyAttempts, http.StatusTooManyRequests, "TOO_MANY_ATTEMPTS", nil},
	{identity.ErrGoogleNotConfigured, http.StatusConflict, "GOOGLE_NOT_CONFIGURED", nil},
	{identity.ErrGoogleRefused, http.StatusUnauthorized, "GOOGLE_REFUSED", nil},
	{identity.ErrGoogleNotLinked, http.StatusUnauthorized, "GOOGLE_NOT_LINKED", nil},
	{identity.ErrGoogleTaken, http.StatusConflict, "GOOGLE_TAKEN", nil},
	{identity.ErrSetupRefused, http.StatusForbidden, "SETUP_REFUSED", nil},
	{identity.ErrNotOwner, http.StatusForbidden, "FORBIDDEN", nil},
	{identity.ErrWrongPassword, http.StatusForbidden, "WRONG_PASSWORD", nil},
	{identity.ErrEmailTaken, http.StatusConflict, "EMAIL_TAKEN", nil},
	{identity.ErrUserNotFound, http.StatusNotFound, "NOT_FOUND", nil},
	{identity.ErrAPIKeyNotFound, http.StatusNotFound, "NOT_FOUND", nil},
	{identity.ErrTooManyAPIKeys, http.StatusConflict, "TOO_MANY_API_KEYS", nil},
	{identity.ErrInvalidAPIKey, http.StatusBadRequest, "VALIDATION_FAILED", []fieldError{{"name", "INVALID_NAME"}}},
	{identity.ErrInvalidEmail, http.StatusBadRequest, "VALIDATION_FAILED", []fieldError{{"email", "INVALID_EMAIL"}}},
	{identity.ErrInvalidPassword, http.StatusBadRequest, "VALIDATION_FAILED", []fieldError{{"password", "INVALID_PASSWORD"}}},
	{settings.ErrUnknownKey, http.StatusNotFound, "NOT_FOUND", nil},
	{settings.ErrInvalidValue, http.StatusBadRequest, "VALIDATION_FAILED", []fieldError{{"value", "INVALID_VALUE"}}},
	{app.ErrEventNotFound, http.StatusNotFound, "NOT_FOUND", nil},
	{app.ErrInvalidCursor, http.StatusBadRequest, "INVALID_PARAMETER", []fieldError{{"cursor", "INVALID"}}},
	{observability.ErrDeadLetterNotFound, http.StatusNotFound, "NOT_FOUND", nil},
	{observability.ErrAlreadyResolved, http.StatusConflict, "ALREADY_RESOLVED", nil},
	{market.ErrAssetNotFound, http.StatusNotFound, "NOT_FOUND", nil},
	{market.ErrOptionNotFound, http.StatusNotFound, "NOT_FOUND", nil},
	{market.ErrNoRate, http.StatusBadRequest, "VALIDATION_FAILED", []fieldError{{"date", "NO_RATE"}}},
	{market.ErrOutdatedPrices, http.StatusConflict, "OUTDATED_PRICES", nil},
	{strategy.ErrNotFound, http.StatusNotFound, "NOT_FOUND", nil},
	{strategy.ErrUnknownStrategy, http.StatusNotFound, "NOT_FOUND", nil},
	{strategy.ErrCustomNotFound, http.StatusNotFound, "NOT_FOUND", nil},
	{strategy.ErrBuiltIn, http.StatusConflict, "BUILT_IN_STRATEGY", nil},
	{strategy.ErrTooManyCustom, http.StatusConflict, "TOO_MANY_CUSTOM_STRATEGIES", nil},
	{strategy.ErrNotOpen, http.StatusConflict, "ALREADY_DECIDED", nil},
	{strategy.ErrInvalidLegs, http.StatusBadRequest, "VALIDATION_FAILED", []fieldError{{"legs", "INVALID_LEGS"}}},
	{strategy.ErrInvalidExit, http.StatusBadRequest, "VALIDATION_FAILED", []fieldError{{"day", "INVALID_EXIT"}}},
	{strategy.ErrNoChart, http.StatusConflict, "TOO_LITTLE_HISTORY", nil},
	{strategy.ErrNoLaterSessions, http.StatusBadRequest, "NO_LATER_SESSIONS", []fieldError{{"date", "NO_LATER_SESSIONS"}}},
	{strategy.ErrTooManyStrategies, http.StatusConflict, "TOO_MANY_STRATEGIES", nil},
	{strategy.ErrMixedExpiries, http.StatusBadRequest, "VALIDATION_FAILED", []fieldError{{"legs", "MIXED_EXPIRIES"}}},
	{journal.ErrNotFound, http.StatusNotFound, "NOT_FOUND", nil},
	{journal.ErrClosed, http.StatusConflict, "ALREADY_CLOSED", nil},
	{journal.ErrInvalidQuantity, http.StatusBadRequest, "VALIDATION_FAILED", []fieldError{{"quantity", "INVALID_QUANTITY"}}},
	{journal.ErrInvalidPrice, http.StatusBadRequest, "VALIDATION_FAILED", []fieldError{{"price", "INVALID_PRICE"}}},
	{journal.ErrInvalidDay, http.StatusBadRequest, "VALIDATION_FAILED", []fieldError{{"day", "INVALID_DAY"}}},
	{journal.ErrInvalidReason, http.StatusBadRequest, "VALIDATION_FAILED", []fieldError{{"reason", "INVALID_REASON"}}},
	{journal.ErrNotesTooLong, http.StatusBadRequest, "VALIDATION_FAILED", []fieldError{{"notes", "INVALID_MAX"}}},
	{journal.ErrInvalidLegs, http.StatusBadRequest, "INVALID_LEGS", nil},
	{journal.ErrStopRequired, http.StatusBadRequest, "STOP_REQUIRED", nil},
	{journal.ErrNoManage, http.StatusBadRequest, "NOT_MANAGED", nil},
	{journal.ErrInvalidPlan, http.StatusBadRequest, "VALIDATION_FAILED", []fieldError{{"plan", "INVALID_PLAN"}}},
	{journal.ErrHasLegs, http.StatusConflict, "CLOSED_BY_LEG", nil},
	{journal.ErrLegNotFound, http.StatusNotFound, "NOT_FOUND", nil},
	{journal.ErrLegClosed, http.StatusConflict, "ALREADY_CLOSED", nil},
	{journal.ErrLegOpen, http.StatusConflict, "LEG_OPEN", nil},
	{fundamentals.ErrUnknownCompany, http.StatusNotFound, "NOT_FOUND", nil},
	{portfolio.ErrUnknownFile, http.StatusBadRequest, "UNKNOWN_FILE", []fieldError{{"file", "UNKNOWN_FILE"}}},
	{portfolio.ErrFileTooBig, http.StatusRequestEntityTooLarge, "FILE_TOO_BIG", []fieldError{{"file", "INVALID_MAX"}}},
	{portfolio.ErrDuplicateFile, http.StatusConflict, "ALREADY_IMPORTED", nil},
	{portfolio.ErrTooManyImports, http.StatusConflict, "TOO_MANY_IMPORTS", nil},
	{portfolio.ErrNotFound, http.StatusNotFound, "NOT_FOUND", nil},
	{jobs.ErrUnknownJob, http.StatusNotFound, "NOT_FOUND", nil},
	{jobs.ErrInvalidDate, http.StatusBadRequest, "VALIDATION_FAILED", []fieldError{{"date", "INVALID_DATE"}}},
	{jobs.ErrAlreadyQueued, http.StatusConflict, "ALREADY_QUEUED", nil},
	{alerts.ErrInvalidRule, http.StatusBadRequest, "VALIDATION_FAILED", []fieldError{{"tickers", "INVALID_RULE"}}},
	{alerts.ErrNoRule, http.StatusNotFound, "NOT_FOUND", nil},
	{alerts.ErrNotLinked, http.StatusNotFound, "NOT_FOUND", nil},
	{alerts.ErrTelegramUnavailable, http.StatusConflict, "TELEGRAM_NOT_CONFIGURED", nil},
	{watch.ErrInvalid, http.StatusBadRequest, "VALIDATION_FAILED", []fieldError{{"buy_below", "INVALID_WATCH"}}},
	{watch.ErrUnknownAsset, http.StatusNotFound, "NOT_FOUND", nil},
	{watch.ErrNotFound, http.StatusNotFound, "NOT_FOUND", nil},
	{watch.ErrFull, http.StatusConflict, "WATCHLIST_FULL", nil},
	{realtime.ErrInvalid, http.StatusBadRequest, "INVALID_BARS", nil},
	{realtime.ErrNoLiveQuote, http.StatusConflict, "NO_LIVE_QUOTE", nil},
	{realtime.ErrNoLiveIdeas, http.StatusNotFound, "NO_LIVE_IDEAS", nil},
	{tenancy.ErrInvalidName, http.StatusBadRequest, "VALIDATION_FAILED", []fieldError{{"tenant_name", "INVALID_NAME"}}},
}

// fail answers with the problem for an error of a use case.
func (d Base) fail(c *gin.Context, err error) {
	status, code, fields := d.describe(c, err)
	abort(c, status, code, fields...)
}

// describe tells the client what it may know about an error. It logs an
// unexpected error and hides it from the client.
func (d Base) describe(c *gin.Context, err error) (status int, code string, fields []fieldError) {
	for _, e := range expected {
		if errors.Is(err, e.err) {
			return e.status, e.code, e.fields
		}
	}
	d.Log.ErrorContext(c.Request.Context(), "request failed", "request_id", requestID(c), "error", err)
	return http.StatusInternalServerError, "INTERNAL_ERROR", nil
}
