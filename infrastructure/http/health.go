package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

const readinessTimeout = 2 * time.Second

type healthStatus struct {
	Status string `json:"status"`
}

func getLiveness(c *gin.Context) {
	c.JSON(http.StatusOK, healthStatus{Status: "ok"})
}

func getReadiness(database Pinger, log *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), readinessTimeout)
		defer cancel()
		if err := database.PingContext(ctx); err != nil {
			log.ErrorContext(ctx, "database is not reachable", "request_id", requestID(c), "error", err)
			abort(c, http.StatusServiceUnavailable, "NOT_READY")
			return
		}
		c.JSON(http.StatusOK, healthStatus{Status: "ok"})
	}
}
