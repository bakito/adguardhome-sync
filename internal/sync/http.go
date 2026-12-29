package sync

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/bakito/adguardhome-sync/internal/log"
	"github.com/bakito/adguardhome-sync/internal/metrics"
	"github.com/bakito/adguardhome-sync/internal/sync/static"
	"github.com/bakito/adguardhome-sync/version"
)

func (w *worker) handleSync(c *gin.Context) {
	l.With("remote-addr", c.Request.RemoteAddr).Info("Starting sync from API")
	w.sync()
}

func (w *worker) handleRoot(c *gin.Context) {
	c.HTML(http.StatusOK, "index.html", map[string]any{
		"DarkMode":   w.cfg.API.DarkMode,
		"Version":    version.Version,
		"Build":      version.Build,
		"SyncStatus": w.status(),
		"SignedIn":   c.GetBool("signedIn"),
	})
}

func (*worker) handleLogs(c *gin.Context) {
	c.Data(http.StatusOK, "text/plain", []byte(strings.Join(log.Logs(), "")))
}

func (*worker) handleClearLogs(c *gin.Context) {
	log.Clear()
	c.Status(http.StatusOK)
}

func (w *worker) handleStatus(c *gin.Context) {
	c.JSON(http.StatusOK, w.status())
}

func (*worker) handleLivez(c *gin.Context) {
	c.Status(http.StatusOK)
}

func (w *worker) handleReadyz(c *gin.Context) {
	status := w.status()

	if status.Origin.Status != StatusSuccess {
		c.Status(http.StatusServiceUnavailable)
		return
	}

	for _, replica := range status.Replicas {
		if replica.Status != StatusSuccess && replica.Status != StatusInfo {
			c.Status(http.StatusServiceUnavailable)
			return
		}
	}

	c.Status(http.StatusOK)
}

func (w *worker) router() *gin.Engine {
	r := gin.New()
	r.Use(gin.Recovery())
	r.SetHTMLTemplate(static.Template())

	r.HEAD("/livez", w.handleLivez)
	r.GET("/livez", w.handleLivez)
	r.HEAD("/liveness", w.handleLivez)
	r.GET("/liveness", w.handleLivez)
	r.HEAD("/readyz", w.handleReadyz)
	r.GET("/readyz", w.handleReadyz)
	r.HEAD("/readiness", w.handleReadyz)
	r.GET("/readiness", w.handleReadyz)
	r.HEAD("/healthz", w.handleLivez)
	r.GET("/healthz", w.handleLivez)

	if !w.cfg.API.ManagementEnabled() {
		return r
	}

	auth := newDashboardAuth(w.cfg.API)
	r.Use(auth.protect)
	var dashboard, api gin.IRouter = r, r
	if w.cfg.API.Username != "" && w.cfg.API.Password != "" {
		r.GET("/login", auth.login)
		r.POST("/login", auth.login)
		r.POST("/logout", auth.logout)
		dashboard = r.Group("/", auth.requireSession)
		api = r.Group("/", auth.requireAPI)
	}

	api.POST("/api/v1/sync", w.handleSync)
	api.GET("/api/v1/logs", w.handleLogs)
	api.POST("/api/v1/clear-logs", w.handleClearLogs)
	api.GET("/api/v1/status", w.handleStatus)
	static.HandleResources(r, dashboard)
	dashboard.GET("/", w.handleRoot)
	if w.cfg.API.Metrics.Enabled {
		api.GET("/metrics", metrics.Handler())
	}
	return r
}

func (w *worker) listenAndServe() {
	sl := l.With("port", w.cfg.API.Port)
	if w.cfg.API.TLS.Enabled() {
		c, k := w.cfg.API.TLS.Certs()
		sl = sl.With("tls-cert", c).With("tls-key", k)
	}
	sl.Info("Starting API server")

	ctx, cancel := context.WithCancel(context.Background())

	gin.SetMode(gin.ReleaseMode)
	r := w.router()
	if !w.cfg.API.ManagementEnabled() {
		sl.Warn("Serving health checks only. Set api.username and api.password to enable management access.")
	} else if w.cfg.API.Metrics.Enabled {
		go w.startScraping()
	}

	httpServer := &http.Server{
		Addr:              fmt.Sprintf(":%d", w.cfg.API.Port),
		Handler:           r,
		BaseContext:       func(_ net.Listener) context.Context { return ctx },
		ReadHeaderTimeout: 1 * time.Second,
	}

	go func() {
		var err error
		if w.cfg.API.TLS.Enabled() {
			err = httpServer.ListenAndServeTLS(w.cfg.API.TLS.Certs())
		} else {
			err = httpServer.ListenAndServe()
		}

		if !errors.Is(err, http.ErrServerClosed) {
			l.With("error", err).Fatalf("HTTP server ListenAndServe")
		}
	}()

	signalChan := make(chan os.Signal, 1)

	signal.Notify(
		signalChan,
		syscall.SIGHUP,  // kill -SIGHUP XXXX
		syscall.SIGINT,  // kill -SIGINT XXXX or Ctrl+c
		syscall.SIGQUIT, // kill -SIGQUIT XXXX
	)

	<-signalChan
	l.Info("os.Interrupt - shutting down...")

	go func() {
		<-signalChan
		l.Fatal("os.Kill - terminating...")
	}()

	gracefulCtx, cancelShutdown := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelShutdown()

	if w.cron != nil {
		l.Info("Stopping cron")
		w.cron.Stop()
	}

	if err := httpServer.Shutdown(gracefulCtx); err != nil {
		l.With("error", err).Error("Shutdown error")
		defer os.Exit(1)
	} else {
		l.Info("API server stopped")
	}

	// manually cancel context if not using httpServer.RegisterOnShutdown(cancel)
	cancel()
}

type Status string

const (
	StatusDanger  Status = "danger"
	StatusWarning Status = "warning"
	StatusSuccess Status = "success"
	StatusInfo    Status = "info"
)

type syncStatus struct {
	SyncRunning bool            `json:"syncRunning"`
	Origin      replicaStatus   `json:"origin"`
	Replicas    []replicaStatus `json:"replicas"`
}

type replicaStatus struct {
	Host              string `json:"host"`
	URL               string `json:"url"`
	Status            Status `json:"status"`
	Error             string `json:"error,omitempty"`
	ProtectionEnabled *bool  `json:"protection_enabled"`
}
