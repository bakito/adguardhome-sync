package sync

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/bakito/adguardhome-sync/internal/client/model"
	"github.com/bakito/adguardhome-sync/internal/sync/static"
	"github.com/bakito/adguardhome-sync/internal/types"
)

func TestWorker_handleRoot(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		theme   string
		metrics bool
	}{
		{"light", false},
		{"light", true},
		{"dark", false},
		{"dark", true},
	} {
		t.Run(fmt.Sprintf("%s/metrics=%t", tc.theme, tc.metrics), func(t *testing.T) {
			env := newTestEnv(t)
			env.w.cfg.API.DarkMode = tc.theme == "dark"
			env.w.cfg.API.Metrics.Enabled = tc.metrics
			env.w.cfg.Origin = &types.AdGuardInstance{WebHost: "origin.test", WebURL: "https://origin.test/admin/"}
			env.w.cfg.Replicas = []types.Replica{
				{WebHost: "replica.test", WebURL: "https://replica.test/ui/"},
				{WebHost: "dns <west>", WebURL: "https://west.test/"},
			}
			env.cl.EXPECT().Status().Return(&model.ServerStatus{ProtectionEnabled: true}, nil)
			env.cl.EXPECT().Status().Return(&model.ServerStatus{ProtectionEnabled: false}, nil)
			env.cl.EXPECT().Status().Return(nil, errors.New("connection failed <timeout>"))

			r := gin.New()
			r.SetHTMLTemplate(static.Template())
			group := r.Group("/sync")
			group.GET("/", env.w.handleRoot)
			static.HandleResources(group, group)

			page := dashboardGET(t, r, "/sync/", "text/html")
			for _, want := range []string{
				`data-theme="` + tc.theme + `"`,
				`id="instances"`, `id="sync"`, `id="logs"`,
				`href="https://origin.test/admin/"`, `href="https://replica.test/ui/"`,
				`data-enabled="true"`, `data-enabled="false"`, `data-enabled=""`,
				"dns &lt;west&gt;", "connection failed &lt;timeout&gt;",
			} {
				if !strings.Contains(page, want) {
					t.Errorf("dashboard missing %q", want)
				}
			}

			// Enabling Prometheus must not add statistics or chart assets to the dashboard.
			lower := strings.ToLower(page)
			for _, unwanted := range []string{
				`id="metrics"`, "<canvas", "dns queries", "blocked by filters",
				"lib/metrics", "lib/chart", "lib/jquery", "lib/bootstrap", "lib/popper",
			} {
				if strings.Contains(lower, unwanted) {
					t.Errorf("unexpected dashboard content %q", unwanted)
				}
			}

			// Resources must resolve under the same prefix as the dashboard.
			for path, contentType := range map[string]string{
				"logo.svg":          "image/svg+xml",
				"favicon.ico":       "image/x-icon",
				"lib/theme.js":      "application/javascript",
				"lib/dashboard.css": "text/css",
				"lib/dashboard.js":  "application/javascript",
				"lib/logs.css":      "text/css",
				"lib/logs.js":       "application/javascript",
			} {
				if !strings.Contains(page, `"`+path+`"`) {
					t.Errorf("missing relative resource %q", path)
				}
				dashboardGET(t, r, "/sync/"+path, contentType)
			}
		})
	}
}

func dashboardGET(t *testing.T, h http.Handler, path, contentType string) string {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, http.NoBody))
	if rec.Code != http.StatusOK || rec.Body.Len() == 0 {
		t.Fatalf("GET %s returned %d with %d bytes", path, rec.Code, rec.Body.Len())
	}
	if got, _, _ := strings.Cut(rec.Header().Get("Content-Type"), ";"); got != contentType {
		t.Errorf("GET %s content type = %q, want %q", path, got, contentType)
	}
	return rec.Body.String()
}
