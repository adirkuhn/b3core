package httpapi

import (
	"crypto/rand"
	"crypto/subtle"
	"net/http"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"

	app "github.com/adirkuhn/b3core/application/identity"
	"github.com/adirkuhn/b3core/domain/identity"
)

const (
	googleCookie        = "__Host-google"
	googleCookieSeconds = 600

	purposeLogIn = "login"
	purposeLink  = "link"
)

// googleFlow is what the browser keeps while the user is at Google. It ties the
// answer to the browser that started the flow.
type googleFlow struct {
	purpose, state, nonce, verifier string
}

func (f googleFlow) String() string {
	return strings.Join([]string{f.purpose, f.state, f.nonce, f.verifier}, ".")
}

func parseGoogleFlow(text string) (googleFlow, bool) {
	parts := strings.Split(text, ".")
	if len(parts) != 4 {
		return googleFlow{}, false
	}
	return googleFlow{parts[0], parts[1], parts[2], parts[3]}, true
}

func (d API) startGoogle(c *gin.Context) {
	flow := googleFlow{
		purpose: c.DefaultQuery("purpose", purposeLogIn),
		state:   rand.Text(),
		nonce:   rand.Text(),
		// PKCE wants at least 43 characters.
		verifier: rand.Text() + rand.Text(),
	}
	switch flow.purpose {
	case purposeLogIn:
	case purposeLink:
		// This GET changes the account in the end, so other sites may not start it.
		if c.GetHeader("Sec-Fetch-Site") == "cross-site" {
			abort(c, http.StatusForbidden, "CROSS_ORIGIN")
			return
		}
		if _, err := d.currentUser(c); err != nil {
			d.fail(c, err)
			return
		}
	default:
		invalidParameter(c, "purpose")
		return
	}
	target, err := d.Google.AuthURL(c.Request.Context(), flow.state, flow.nonce, flow.verifier)
	if err != nil {
		d.fail(c, err)
		return
	}
	setCookie(c, googleCookie, flow.String(), googleCookieSeconds)
	c.Redirect(http.StatusFound, target)
}

// finishGoogle shows errors through a redirect, because a person sees them.
func (d API) finishGoogle(c *gin.Context) {
	text, _ := c.Cookie(googleCookie)
	setCookie(c, googleCookie, "", -1)
	flow, ok := parseGoogleFlow(text)
	page := "/login"
	if flow.purpose == purposeLink {
		page = "/account"
	}
	if !ok || c.Query("code") == "" || subtle.ConstantTimeCompare([]byte(c.Query("state")), []byte(flow.state)) != 1 {
		d.redirectWithError(c, page, identity.ErrGoogleRefused)
		return
	}
	finish := d.finishGoogleLogIn
	if flow.purpose == purposeLink {
		finish = d.finishGoogleLink
	}
	target, err := finish(c, flow)
	if err != nil {
		d.redirectWithError(c, page, err)
		return
	}
	c.Redirect(http.StatusFound, target)
}

func (d API) finishGoogleLogIn(c *gin.Context, flow googleFlow) (string, error) {
	subject, err := d.Google.Subject(c.Request.Context(), c.Query("code"), flow.nonce, flow.verifier)
	if err != nil {
		return "", err
	}
	out, err := d.LogInWithGoogle.Execute(c.Request.Context(), app.GoogleInput{Subject: subject, CorrelationID: correlationID(c)})
	if err != nil {
		return "", err
	}
	startSession(c, out)
	return "/", nil
}

func (d API) finishGoogleLink(c *gin.Context, flow googleFlow) (string, error) {
	user, err := d.currentUser(c)
	if err != nil {
		return "", err
	}
	subject, err := d.Google.Subject(c.Request.Context(), c.Query("code"), flow.nonce, flow.verifier)
	if err != nil {
		return "", err
	}
	err = d.LinkGoogle.Execute(c.Request.Context(), app.LinkGoogleInput{Identity: user, Subject: subject, CorrelationID: correlationID(c)})
	return "/account?google=linked", err
}

func (d API) currentUser(c *gin.Context) (identity.Identity, error) {
	return authenticated(c, d.Authenticate)
}

func (d Base) redirectWithError(c *gin.Context, page string, err error) {
	status, code, _ := d.describe(c, err)
	if status < http.StatusInternalServerError { // describe has logged the others
		d.Log.WarnContext(c.Request.Context(), "google login refused", "request_id", requestID(c), "error", err)
	}
	c.Redirect(http.StatusFound, page+"?error="+url.QueryEscape(code))
}
