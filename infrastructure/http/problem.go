package httpapi

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// problem is the body of every error response, based on RFC 9457. It never
// contains the cause, which is only logged.
type problem struct {
	Type      string `json:"type"`
	Title     string `json:"title"`
	Status    int    `json:"status"`
	Code      string `json:"code"`
	RequestID string `json:"request_id"`
}

// abort ends the request with a problem. Clients branch on the code.
func abort(c *gin.Context, status int, code string) {
	c.Header("Content-Type", "application/problem+json")
	c.AbortWithStatusJSON(status, problem{
		Type:      "about:blank",
		Title:     http.StatusText(status),
		Status:    status,
		Code:      code,
		RequestID: requestID(c),
	})
}
