package httpapi

import (
	"fmt"
	"log/slog"
	"net/http"
	"runtime/debug"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

const requestIDKey = "request_id"

// identify gives each request a new ID. It ignores one sent by the client,
// which could forge log entries.
func identify(c *gin.Context) {
	id := uuid.Must(uuid.NewV7()).String()
	c.Set(requestIDKey, id)
	c.Header("X-Request-ID", id)
}

func requestID(c *gin.Context) string {
	return c.GetString(requestIDKey)
}

// correlationID links the events of a request to its log entries.
func correlationID(c *gin.Context) uuid.UUID {
	return uuid.MustParse(requestID(c))
}

// refuseOtherOrigins stops other sites from using the session cookie.
func refuseOtherOrigins() gin.HandlerFunc {
	protection := http.NewCrossOriginProtection()
	return func(c *gin.Context) {
		if err := protection.Check(c.Request); err != nil {
			abort(c, http.StatusForbidden, "CROSS_ORIGIN")
		}
	}
}

func secureHeaders(c *gin.Context) {
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Cache-Control", "no-store")
}

// logRequests leaves out the query string, which may contain personal data.
func logRequests(log *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		fields := []any{
			"request_id", requestID(c),
			"method", c.Request.Method,
			"path", c.Request.URL.Path,
			"status", c.Writer.Status(),
			"duration_ms", time.Since(start).Milliseconds(),
		}
		if grant, ok := grantOf(c); ok {
			fields = append(fields, "api_key_id", grant.KeyID)
		}
		log.InfoContext(c.Request.Context(), "request", fields...)
	}
}

func recoverPanics(log *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if p := recover(); p != nil {
				log.ErrorContext(c.Request.Context(), "panic", "request_id", requestID(c),
					"error", fmt.Sprint(p), "stack", string(debug.Stack()))
				abort(c, http.StatusInternalServerError, "INTERNAL_ERROR")
			}
		}()
		c.Next()
	}
}
