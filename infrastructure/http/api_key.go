package httpapi

import (
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	app "github.com/adirkuhn/b3core/application/identity"
	"github.com/adirkuhn/b3core/domain/identity"
)

const (
	grantKey = "grant"
	// sessionLimit is generous, because a page sends several requests.
	sessionLimit = 600
)

// requireUser accepts an API key or a session. A request with an Authorization
// header never uses the session.
func (d API) requireUser(c *gin.Context) {
	header := c.GetHeader("Authorization")
	if header == "" {
		user, err := authenticated(c, d.Authenticate)
		if err != nil {
			d.fail(c, err)
			return
		}
		c.Set(userKey, user)
		d.limitSession(c)
		return
	}
	scheme, token, _ := strings.Cut(header, " ")
	if !strings.EqualFold(scheme, "Bearer") {
		d.fail(c, identity.ErrNotAuthenticated)
		return
	}
	grant, err := d.AuthenticateKey.Execute(c.Request.Context(), token)
	if err != nil {
		d.fail(c, err)
		return
	}
	c.Set(userKey, grant.Identity)
	c.Set(grantKey, grant)
	left, reset, ok := d.Limiter.Take("keys of "+grant.Identity.UserID.String(), grant.RequestsPerMinute)
	c.Header("RateLimit-Limit", strconv.Itoa(grant.RequestsPerMinute))
	c.Header("RateLimit-Remaining", strconv.Itoa(left))
	c.Header("RateLimit-Reset", seconds(reset))
	switch {
	case !ok:
		refuseBusy(c, reset)
	case grant.Realtime && !realtimeRoutes[c.Request.Method+" "+c.FullPath()]:
		abort(c, http.StatusForbidden, "REALTIME_KEY")
	case !grant.Realtime && !grant.MayWrite && c.Request.Method != http.MethodGet:
		abort(c, http.StatusForbidden, "READ_ONLY_KEY")
	}
}

// realtimeRoutes are all that a key of the realtime kind reaches, so that a
// key kept on the computer of a MetaTrader 5 can do nothing else.
var realtimeRoutes = map[string]bool{
	"POST /api/v1/realtime/bars":   true,
	"POST /api/v1/realtime/quotes": true,
	"GET /api/v1/realtime/tickers": true,
	"GET /api/v1/realtime/focus":   true,
}

// limitSession follows a middleware that has found the user.
func (d API) limitSession(c *gin.Context) {
	if _, reset, ok := d.Limiter.Take("session of "+userOf(c).UserID.String(), sessionLimit); !ok {
		refuseBusy(c, reset)
	}
}

// requireMarketData keeps prices of B3 from API keys when a platform admin
// has closed them.
func requireMarketData(c *gin.Context) {
	if grant, ok := grantOf(c); ok && !grant.MarketData {
		abort(c, http.StatusForbidden, "MARKET_DATA_DISABLED")
	}
}

// grantOf returns false for a request without an API key.
func grantOf(c *gin.Context) (app.Grant, bool) {
	grant, ok := c.Get(grantKey)
	if !ok {
		return app.Grant{}, false
	}
	return grant.(app.Grant), true
}

func refuseBusy(c *gin.Context, reset time.Duration) {
	c.Header("Retry-After", seconds(reset))
	abort(c, http.StatusTooManyRequests, "RATE_LIMITED")
}

func seconds(d time.Duration) string { return strconv.Itoa(int(math.Ceil(d.Seconds()))) }
