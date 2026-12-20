package httpapi

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	app "github.com/adirkuhn/b3core/application/identity"
	"github.com/adirkuhn/b3core/domain/identity"
)

const (
	// The prefix makes browsers refuse the cookie unless it is secure and
	// belongs to exactly this host.
	sessionCookie = "__Host-session"
	userKey       = "user"
)

type logInRequest struct {
	Email    string `json:"email" validate:"required,min=3,max=254"`
	Password string `json:"password" validate:"required,max=512"`
}

type sessionStarted struct {
	ExpiresAt time.Time `json:"expires_at"`
}

type currentUser struct {
	ID            uuid.UUID `json:"id"`
	URI           string    `json:"uri"`
	TenantID      uuid.UUID `json:"tenant_id"`
	Email         string    `json:"email"`
	Role          string    `json:"role"`
	PlatformAdmin bool      `json:"platform_admin"`
}

func (d API) logIn(c *gin.Context) {
	var body logInRequest
	if !decode(c, &body) {
		return
	}
	out, err := d.LogIn.Execute(c.Request.Context(), app.LogInInput{
		Email: body.Email, Password: body.Password, Address: c.ClientIP(), CorrelationID: correlationID(c),
	})
	if err != nil {
		d.fail(c, err)
		return
	}
	startSession(c, out)
	c.JSON(http.StatusCreated, sessionStarted{ExpiresAt: out.ExpiresAt})
}

func getSession(c *gin.Context) {
	user := userOf(c)
	c.JSON(http.StatusOK, currentUser{
		ID: user.UserID, URI: identity.URI(user.UserID), TenantID: user.TenantID,
		Email: user.Email, Role: string(user.Role), PlatformAdmin: user.PlatformAdmin,
	})
}

func (d API) logOut(c *gin.Context) {
	token, _ := c.Cookie(sessionCookie)
	err := d.LogOut.Execute(c.Request.Context(), app.LogOutInput{
		Token: token, Identity: userOf(c), CorrelationID: correlationID(c),
	})
	if err != nil {
		d.fail(c, err)
		return
	}
	setCookie(c, sessionCookie, "", -1)
	c.Status(http.StatusNoContent)
}

func startSession(c *gin.Context, out app.LogInOutput) {
	setCookie(c, sessionCookie, out.Token, int(time.Until(out.ExpiresAt).Seconds()))
}

func setCookie(c *gin.Context, name, value string, maxAge int) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name: name, Value: value, Path: "/", MaxAge: maxAge,
		Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode,
	})
}

// requireSession lets only logged in users pass.
func (d Base) requireSession(authenticate Authenticate) gin.HandlerFunc {
	return func(c *gin.Context) {
		user, err := authenticated(c, authenticate)
		if err != nil {
			d.fail(c, err)
			return
		}
		c.Set(userKey, user)
	}
}

func authenticated(c *gin.Context, authenticate Authenticate) (identity.Identity, error) {
	token, err := c.Cookie(sessionCookie)
	if err != nil || token == "" {
		return identity.Identity{}, identity.ErrNotAuthenticated
	}
	return authenticate.Execute(c.Request.Context(), token)
}

// userOf returns the user that requireSession found.
func userOf(c *gin.Context) identity.Identity {
	return c.MustGet(userKey).(identity.Identity)
}
