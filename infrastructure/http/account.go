package httpapi

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	app "github.com/adirkuhn/b3core/application/identity"
	"github.com/adirkuhn/b3core/domain/identity"
	"github.com/adirkuhn/b3core/domain/tenancy"
)

type newAPIKey struct {
	Name          string `json:"name" validate:"required,max=100"`
	Access        string `json:"access" validate:"oneof=read write realtime"`
	ExpiresInDays int    `json:"expires_in_days" validate:"min=1,max=365"`
}

type apiKeyView struct {
	ID         uuid.UUID  `json:"id"`
	URI        string     `json:"uri"`
	UserID     uuid.UUID  `json:"user_id"`
	Email      string     `json:"email"`
	Name       string     `json:"name"`
	Hint       string     `json:"hint"`
	Access     string     `json:"access"`
	CreatedAt  time.Time  `json:"created_at"`
	ExpiresAt  time.Time  `json:"expires_at"`
	LastUsedAt *time.Time `json:"last_used_at,omitempty"`
}

type createdAPIKey struct {
	Token string     `json:"token"`
	Key   apiKeyView `json:"key"`
}

func viewAPIKey(k identity.APIKey) apiKeyView {
	return apiKeyView{ID: k.ID, URI: k.URI(), UserID: k.UserID, Email: k.Email, Name: k.Name, Hint: k.Hint, Access: string(k.Access),
		CreatedAt: k.CreatedAt, ExpiresAt: k.ExpiresAt, LastUsedAt: k.LastUsedAt}
}

func (d API) createAPIKey(c *gin.Context) {
	var body newAPIKey
	if !decode(c, &body) {
		return
	}
	key, token, err := d.APIKeys.Create(c.Request.Context(), app.CreateAPIKeyInput{User: userOf(c), Name: body.Name,
		Access: identity.Access(body.Access), Days: body.ExpiresInDays, Origin: originOf(c)})
	if err != nil {
		d.fail(c, err)
		return
	}
	c.JSON(http.StatusCreated, createdAPIKey{Token: token, Key: viewAPIKey(key)})
}

func (d API) listAPIKeys(c *gin.Context) {
	before, limit, ok := idPage(c)
	if !ok {
		return
	}
	found, err := d.APIKeys.List(c.Request.Context(), userOf(c), identity.Page{Before: before, Limit: limit + 1})
	if err != nil {
		d.fail(c, err)
		return
	}
	found, next := cutPage(found, limit, func(k identity.APIKey) uuid.UUID { return k.ID })
	c.JSON(http.StatusOK, list[apiKeyView]{Items: mapped(found, viewAPIKey), NextCursor: next})
}

func (d API) revokeAPIKey(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	if err := d.APIKeys.Revoke(c.Request.Context(), userOf(c), id, originOf(c)); err != nil {
		d.fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

type newMember struct {
	Email    string `json:"email" validate:"required,min=3,max=254"`
	Password string `json:"password" validate:"required,min=12,max=128"`
}

type userView struct {
	ID        uuid.UUID `json:"id"`
	URI       string    `json:"uri"`
	Email     string    `json:"email"`
	Role      string    `json:"role"`
	CreatedAt time.Time `json:"created_at"`
}

func viewUser(u identity.User) userView {
	return userView{ID: u.ID, URI: u.URI(), Email: u.Email, Role: string(u.Role), CreatedAt: u.CreatedAt}
}

func (d API) listUsers(c *gin.Context) {
	before, limit, ok := idPage(c)
	if !ok {
		return
	}
	found, err := d.Members.List(c.Request.Context(), userOf(c), identity.Page{Before: before, Limit: limit + 1})
	if err != nil {
		d.fail(c, err)
		return
	}
	found, next := cutPage(found, limit, func(u identity.User) uuid.UUID { return u.ID })
	c.JSON(http.StatusOK, list[userView]{Items: mapped(found, viewUser), NextCursor: next})
}

func (d API) createMember(c *gin.Context) {
	var body newMember
	if !decode(c, &body) {
		return
	}
	member, err := d.Members.Create(c.Request.Context(), app.CreateMemberInput{User: userOf(c), Email: body.Email, Password: body.Password, Origin: originOf(c)})
	if err != nil {
		d.fail(c, err)
		return
	}
	c.JSON(http.StatusCreated, viewUser(member))
}

func (d API) removeMember(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	if err := d.Members.Remove(c.Request.Context(), userOf(c), id, originOf(c)); err != nil {
		d.fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

type passwordChange struct {
	Current string `json:"current_password" validate:"required,max=512"`
	New     string `json:"new_password" validate:"required,min=12,max=128"`
}

func (d API) changePassword(c *gin.Context) {
	var body passwordChange
	if !decode(c, &body) {
		return
	}
	token, _ := c.Cookie(sessionCookie)
	err := d.ChangePassword.Execute(c.Request.Context(), app.ChangePasswordInput{User: userOf(c), Current: body.Current, New: body.New,
		SessionToken: token, Address: c.ClientIP(), Origin: originOf(c)})
	if err != nil {
		d.fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

type newTenant struct {
	TenantName string `json:"tenant_name" validate:"required,max=200"`
	Email      string `json:"email" validate:"required,min=3,max=254"`
	Password   string `json:"password" validate:"required,min=12,max=128"`
}

type tenantView struct {
	ID        uuid.UUID `json:"id"`
	URI       string    `json:"uri"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
}

func (d Admin) listTenants(c *gin.Context) {
	before, limit, ok := idPage(c)
	if !ok {
		return
	}
	found, err := d.Tenants.List(c.Request.Context(), before, limit+1)
	if err != nil {
		d.fail(c, err)
		return
	}
	found, next := cutPage(found, limit, func(t tenancy.Tenant) uuid.UUID { return t.ID })
	c.JSON(http.StatusOK, list[tenantView]{NextCursor: next, Items: mapped(found, func(t tenancy.Tenant) tenantView {
		return tenantView{ID: t.ID, URI: t.URI(), Name: t.Name, CreatedAt: t.CreatedAt}
	})})
}

func (d Admin) createTenant(c *gin.Context) {
	var body newTenant
	if !decode(c, &body) {
		return
	}
	out, err := d.OpenTenant.Execute(c.Request.Context(), app.OpenTenantInput{TenantName: body.TenantName, Email: body.Email,
		Password: body.Password, Origin: originOf(c)})
	if err != nil {
		d.fail(c, err)
		return
	}
	c.JSON(http.StatusCreated, setUpResult{TenantID: out.TenantID, UserID: out.UserID})
}
