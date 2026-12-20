// Package httpapi serves the HTTP API described in api/openapi.yaml.
package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

// Pinger checks that a dependency answers. *sql.DB implements it.
type Pinger interface {
	PingContext(ctx context.Context) error
}

// NewRouter returns the handler of all routes.
func NewRouter(database Pinger, log *slog.Logger) *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	router := gin.New()
	router.HandleMethodNotAllowed = true
	router.Use(identify, secureHeaders, logRequests(log), recoverPanics(log))
	router.NoRoute(func(c *gin.Context) { abort(c, http.StatusNotFound, "NOT_FOUND") })
	router.NoMethod(func(c *gin.Context) { abort(c, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED") })

	router.GET("/healthz", getLiveness)
	router.GET("/readyz", getReadiness(database, log))
	return router
}

// NewServer returns a server that limits how long a client can occupy it.
func NewServer(addr string, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       time.Minute,
		MaxHeaderBytes:    64 << 10,
	}
}
