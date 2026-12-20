package httpapi

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	app "github.com/adirkuhn/b3core/application/identity"
)

type setUpRequest struct {
	Token      string `json:"token" validate:"required,max=100"`
	TenantName string `json:"tenant_name" validate:"required,max=200"`
	Email      string `json:"email" validate:"required,min=3,max=254"`
	Password   string `json:"password" validate:"required,min=12,max=128"`
}

type setUpResult struct {
	TenantID uuid.UUID `json:"tenant_id"`
	UserID   uuid.UUID `json:"user_id"`
}

func (d Admin) setUp(c *gin.Context) {
	var body setUpRequest
	if !decode(c, &body) {
		return
	}
	out, err := d.SetUp.Execute(c.Request.Context(), app.SetUpInput{
		Token: body.Token, TenantName: body.TenantName, Email: body.Email, Password: body.Password,
		CorrelationID: correlationID(c),
	})
	if err != nil {
		d.fail(c, err)
		return
	}
	c.JSON(http.StatusCreated, setUpResult{TenantID: out.TenantID, UserID: out.UserID})
}
