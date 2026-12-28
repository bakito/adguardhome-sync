package sync

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	gm "go.uber.org/mock/gomock"

	"github.com/bakito/adguardhome-sync/internal/client"
	"github.com/bakito/adguardhome-sync/internal/client/model"
	clientmock "github.com/bakito/adguardhome-sync/internal/mocks/client"
	"github.com/bakito/adguardhome-sync/internal/types"
)

func TestWorker_handleLivez(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := &worker{}

	endpoints := []string{"/livez", "/liveness", "/healthz"}
	for _, ep := range endpoints {
		for _, method := range []string{http.MethodGet, http.MethodHead} {
			t.Run(method+" "+ep, func(t *testing.T) {
				r := gin.New()
				r.GET("/livez", w.handleLivez)
				r.HEAD("/livez", w.handleLivez)
				r.GET("/liveness", w.handleLivez)
				r.HEAD("/liveness", w.handleLivez)
				r.GET("/healthz", w.handleLivez)
				r.HEAD("/healthz", w.handleLivez)

				req := httptest.NewRequestWithContext(t.Context(), method, ep, http.NoBody)
				rec := httptest.NewRecorder()
				r.ServeHTTP(rec, req)

				if rec.Code != http.StatusOK {
					t.Errorf("%s %s status = %v, want %v", method, ep, rec.Code, http.StatusOK)
				}
			})
		}
	}
}

func TestWorker_handleReadyz(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("should return 200 OK when origin and replicas are success", func(t *testing.T) {
		ctrl := gm.NewController(t)
		cl := clientmock.NewMockClient(ctrl)
		cl.EXPECT().Status().Return(&model.ServerStatus{ProtectionEnabled: true}, nil).AnyTimes()

		w := &worker{
			createClient: func(_ types.AdGuardInstance, _ time.Duration) (client.Client, error) {
				return cl, nil
			},
			cfg: &types.Config{
				Origin:   &types.AdGuardInstance{WebURL: "http://origin"},
				Replicas: []types.Replica{{WebURL: "http://replica1"}},
			},
		}

		r := gin.New()
		r.GET("/readyz", w.handleReadyz)
		r.GET("/readiness", w.handleReadyz)

		for _, ep := range []string{"/readyz", "/readiness"} {
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, ep, http.NoBody)
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)

			if rec.Code != http.StatusOK {
				t.Errorf("GET %s status = %v, want %v", ep, rec.Code, http.StatusOK)
			}
		}
	})

	t.Run("should return 503 when origin fails", func(t *testing.T) {
		ctrl := gm.NewController(t)
		cl := clientmock.NewMockClient(ctrl)
		cl.EXPECT().Status().Return(nil, errors.New("connection refused")).AnyTimes()

		w := &worker{
			createClient: func(_ types.AdGuardInstance, _ time.Duration) (client.Client, error) {
				return cl, nil
			},
			cfg: &types.Config{
				Origin:   &types.AdGuardInstance{WebURL: "http://origin"},
				Replicas: []types.Replica{{WebURL: "http://replica1"}},
			},
		}

		r := gin.New()
		r.GET("/readyz", w.handleReadyz)

		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/readyz", http.NoBody)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)

		if rec.Code != http.StatusServiceUnavailable {
			t.Errorf("GET /readyz status = %v, want %v", rec.Code, http.StatusServiceUnavailable)
		}
	})

	t.Run("should return 503 when replica fails", func(t *testing.T) {
		ctrl := gm.NewController(t)
		clOrigin := clientmock.NewMockClient(ctrl)
		clOrigin.EXPECT().Status().Return(&model.ServerStatus{ProtectionEnabled: true}, nil).AnyTimes()

		clReplica := clientmock.NewMockClient(ctrl)
		clReplica.EXPECT().Status().Return(nil, errors.New("replica down")).AnyTimes()

		w := &worker{
			createClient: func(inst types.AdGuardInstance, _ time.Duration) (client.Client, error) {
				if inst.WebURL == "http://origin" {
					return clOrigin, nil
				}
				return clReplica, nil
			},
			cfg: &types.Config{
				Origin:   &types.AdGuardInstance{WebURL: "http://origin"},
				Replicas: []types.Replica{{WebURL: "http://replica1"}},
			},
		}

		r := gin.New()
		r.GET("/readyz", w.handleReadyz)

		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/readyz", http.NoBody)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)

		if rec.Code != http.StatusServiceUnavailable {
			t.Errorf("GET /readyz status = %v, want %v", rec.Code, http.StatusServiceUnavailable)
		}
	})

	t.Run("should stay ready if a replica is unavailable during sync", func(t *testing.T) {
		ctrl := gm.NewController(t)
		cl := clientmock.NewMockClient(ctrl)
		cl.EXPECT().Status().Return(&model.ServerStatus{ProtectionEnabled: true}, nil).AnyTimes()

		w := &worker{
			createClient: func(inst types.AdGuardInstance, _ time.Duration) (client.Client, error) {
				if inst.WebURL == "http://replica1" {
					return nil, errors.New("replica unavailable")
				}
				return cl, nil
			},
			cfg: &types.Config{
				Origin:   &types.AdGuardInstance{WebURL: "http://origin"},
				Replicas: []types.Replica{{WebURL: "http://replica1"}},
			},
		}
		w.running.Store(true)

		r := gin.New()
		r.GET("/readyz", w.handleReadyz)
		r.GET("/readiness", w.handleReadyz)

		t.Run("should return 200 on /readyz and /readiness", func(t *testing.T) {
			for _, ep := range []string{"/readyz", "/readiness", "/readyz", "/readyz"} {
				req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, ep, http.NoBody)
				rec := httptest.NewRecorder()
				r.ServeHTTP(rec, req)

				if rec.Code != http.StatusOK {
					t.Errorf("GET %s status = %v, want %v", ep, rec.Code, http.StatusOK)
				}
			}
		})
	})

	t.Run("should return 503 when origin fails even if allowSync=true", func(t *testing.T) {
		ctrl := gm.NewController(t)
		cl := clientmock.NewMockClient(ctrl)
		cl.EXPECT().Status().Return(nil, errors.New("connection refused")).AnyTimes()

		w := &worker{
			createClient: func(_ types.AdGuardInstance, _ time.Duration) (client.Client, error) {
				return cl, nil
			},
			cfg: &types.Config{
				Origin:   &types.AdGuardInstance{WebURL: "http://origin"},
				Replicas: []types.Replica{{WebURL: "http://replica1"}},
			},
		}
		w.running.Store(true)

		r := gin.New()
		r.GET("/readyz", w.handleReadyz)

		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/readyz?allowSync=true", http.NoBody)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)

		if rec.Code != http.StatusServiceUnavailable {
			t.Errorf("GET /readyz?allowSync=true status = %v, want %v", rec.Code, http.StatusServiceUnavailable)
		}
	})
}
