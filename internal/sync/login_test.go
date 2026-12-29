package sync

import (
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	gm "go.uber.org/mock/gomock"

	"github.com/bakito/adguardhome-sync/internal/client/model"
	"github.com/bakito/adguardhome-sync/internal/types"
)

const testOrigin = "https://sync.test"

func newLoginTestRouter(t *testing.T, api types.API) http.Handler {
	t.Helper()
	gin.SetMode(gin.TestMode)
	env := newTestEnv(t)
	env.w.cfg.API = api
	env.w.cfg.Origin = &types.AdGuardInstance{WebHost: "origin.test", WebURL: "https://origin.test/"}
	env.w.cfg.Replicas = []types.Replica{{WebHost: "replica.test", WebURL: "https://replica.test/"}}
	env.cl.EXPECT().Status().Return(&model.ServerStatus{ProtectionEnabled: true}, nil).AnyTimes()
	env.cl.EXPECT().StatusContext(gm.Any()).Return(&model.ServerStatus{}, nil).AnyTimes()
	return env.w.router()
}

func TestDashboardSignIn(t *testing.T) {
	api := types.API{Username: "operator", Password: "test password & more"}
	router := http.StripPrefix("/prefix", newLoginTestRouter(t, api))
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}

	request := func(method, path string, form url.Values) *http.Request {
		req := httptest.NewRequestWithContext(t.Context(), method, testOrigin+"/prefix"+path, strings.NewReader(form.Encode()))
		if strings.HasPrefix(path, "/api/") {
			req.Header.Set("X-Requested-With", "fetch")
		} else {
			req.Header.Set("Accept", "text/html")
		}
		if method == http.MethodPost {
			req.Header.Set("Origin", testOrigin)
		}
		if form != nil {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
		for _, cookie := range jar.Cookies(req.URL) {
			req.AddCookie(cookie)
		}
		return req
	}
	visit := func(req *http.Request, want int) *httptest.ResponseRecorder {
		t.Helper()
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("%s %s returned %d, want %d", req.Method, req.URL.Path, rec.Code, want)
		}
		if rec.Header().Get("WWW-Authenticate") != "" {
			t.Errorf("%s challenged the browser", req.URL.Path)
		}
		if rec.Code == http.StatusOK && !strings.Contains(rec.Header().Get("Cache-Control"), "no-store") {
			t.Errorf("%s missing Cache-Control: no-store", req.URL.Path)
		}
		if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Errorf("%s missing X-Content-Type-Options: nosniff", req.URL.Path)
		}
		resp := rec.Result()
		defer resp.Body.Close()
		jar.SetCookies(req.URL, resp.Cookies())
		return rec
	}

	// Relative redirects and form actions keep the browser under the proxy prefix.
	start := visit(request(http.MethodGet, "/", nil), http.StatusSeeOther)
	if start.Header().Get("Location") != "login" {
		t.Error("expected a relative redirect to login")
	}
	login := visit(request(http.MethodGet, "/login", nil), http.StatusOK)
	visit(request(http.MethodGet, "/lib/login.css", nil), http.StatusOK)
	visit(request(http.MethodGet, "/lib/login.js", nil), http.StatusOK)
	visit(request(http.MethodGet, "/lib/theme.js", nil), http.StatusOK)
	visit(request(http.MethodGet, "/lib/dashboard.js", nil), http.StatusUnauthorized)
	visit(request(http.MethodPost, "/login", nil), http.StatusBadRequest)
	for _, field := range []string{
		`action="login"`, `name="username"`, `name="password"`,
		`href="https://github.com/bakito/adguardhome-sync"`, `id="theme"`, `src="lib/theme.js"`,
	} {
		if !strings.Contains(login.Body.String(), field) {
			t.Errorf("sign-in page missing %s", field)
		}
	}
	form := url.Values{"username": {api.Username}, "password": {"typo"}}
	failed := visit(request(http.MethodPost, "/login", form), http.StatusUnauthorized)
	if failed.Header().Get("Set-Cookie") != "" || !strings.Contains(failed.Body.String(), "Incorrect username or password") {
		t.Error("failed sign-in must return the form with a generic error and no session")
	}
	form.Set("password", api.Password)
	signedIn := visit(request(http.MethodPost, "/login", form), http.StatusSeeOther)
	if signedIn.Header().Get("Location") != "./" {
		t.Error("expected a relative redirect to the dashboard")
	}
	cookie, err := http.ParseSetCookie(signedIn.Header().Get("Set-Cookie"))
	if err != nil || !cookie.HttpOnly || !cookie.Secure ||
		(cookie.SameSite != http.SameSiteLaxMode && cookie.SameSite != http.SameSiteStrictMode) {
		t.Error("expected a Secure, HttpOnly session cookie with SameSite=Lax or Strict")
	}
	dashboard := visit(request(http.MethodGet, "/", nil), http.StatusOK)
	visit(request(http.MethodGet, "/login", nil), http.StatusSeeOther)
	visit(request(http.MethodGet, "/lib/dashboard.js", nil), http.StatusOK)
	if !strings.Contains(dashboard.Body.String(), `action="logout"`) ||
		!strings.Contains(dashboard.Body.String(), "origin.test") {
		t.Error("signed-in dashboard missing origin or logout form")
	}
	visit(request(http.MethodGet, "/api/v1/status", nil), http.StatusOK)
	visit(request(http.MethodGet, "/api/v1/logs", nil), http.StatusOK)
	otherOrigin := request(http.MethodPost, "/api/v1/clear-logs", nil)
	otherOrigin.Header.Set("Origin", "https://other.test")
	visit(otherOrigin, http.StatusForbidden)
	visit(request(http.MethodPost, "/api/v1/clear-logs", nil), http.StatusOK)

	// A tab opened before sign-out must also lose access, independently of cookie deletion.
	pending := request(http.MethodGet, "/api/v1/status", nil)
	signedOut := visit(request(http.MethodPost, "/logout", url.Values{}), http.StatusSeeOther)
	if signedOut.Header().Get("Location") != "login" {
		t.Error("expected sign-out to return to login")
	}
	visit(pending, http.StatusUnauthorized)
	visit(request(http.MethodGet, "/", nil), http.StatusSeeOther)
}

func TestDashboardAPICompatibility(t *testing.T) {
	api := types.API{Username: "operator", Password: "test password"}
	api.Metrics.Enabled = true
	protected := newLoginTestRouter(t, api)
	api.AllowUnauthenticated = true
	withCredentials := newLoginTestRouter(t, api)
	open := newLoginTestRouter(t, types.API{AllowUnauthenticated: true})
	check := func(router http.Handler, path string, basic bool, want int) {
		t.Helper()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, testOrigin+path, http.NoBody)
		if basic {
			req.SetBasicAuth(api.Username, api.Password)
			req.Header.Set("Accept", "text/html")
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Errorf("GET %s with Basic=%t returned %d, want %d", path, basic, rec.Code, want)
		}
		if want == http.StatusUnauthorized && !strings.HasPrefix(rec.Header().Get("WWW-Authenticate"), "Basic ") {
			t.Errorf("GET %s missing API challenge", path)
		}
	}
	for _, path := range []string{"/api/v1/status", "/api/v1/logs", "/metrics"} {
		check(protected, path, false, http.StatusUnauthorized)
		check(protected, path, true, http.StatusOK)
		check(withCredentials, path, false, http.StatusUnauthorized)
	}
	for _, path := range []string{"/livez", "/liveness", "/readyz", "/readiness", "/healthz"} {
		check(protected, path, false, http.StatusOK)
	}
	for _, path := range []string{"/", "/api/v1/status", "/api/v1/logs"} {
		check(open, path, false, http.StatusOK)
	}
}

func TestHealthOnlyRouter(t *testing.T) {
	for _, api := range []types.API{
		{},
		{Username: "operator"},
		{Password: "test"},
		{Username: "operator", AllowUnauthenticated: true},
		{Password: "test", AllowUnauthenticated: true},
	} {
		api.Metrics.Enabled = true
		router := newLoginTestRouter(t, api)
		for _, tc := range []struct {
			method string
			path   string
			want   int
		}{
			{http.MethodGet, "/livez", http.StatusOK},
			{http.MethodHead, "/liveness", http.StatusOK},
			{http.MethodGet, "/healthz", http.StatusOK},
			{http.MethodGet, "/readyz", http.StatusOK},
			{http.MethodHead, "/readiness", http.StatusOK},
			{http.MethodGet, "/", http.StatusNotFound},
			{http.MethodGet, "/login", http.StatusNotFound},
			{http.MethodGet, "/api/v1/status", http.StatusNotFound},
			{http.MethodGet, "/api/v1/logs", http.StatusNotFound},
			{http.MethodPost, "/api/v1/clear-logs", http.StatusNotFound},
			{http.MethodPost, "/api/v1/sync", http.StatusNotFound},
			{http.MethodGet, "/metrics", http.StatusNotFound},
		} {
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), tc.method, testOrigin+tc.path, http.NoBody))
			if rec.Code != tc.want {
				t.Errorf("%s %s returned %d, want %d", tc.method, tc.path, rec.Code, tc.want)
			}
		}
	}
}

func TestSyncRejectsPartialAPICredentials(t *testing.T) {
	for _, api := range []types.API{
		{Port: 8080, Username: "operator"},
		{Port: 8080, Password: "test", AllowUnauthenticated: true},
	} {
		err := Sync(&types.Config{API: api, Origin: &types.AdGuardInstance{}})
		if err == nil || !strings.Contains(err.Error(), "api.username and api.password") {
			t.Errorf("expected a credential pair error, got %v", err)
		}
	}
}

func TestDashboardCredentials(t *testing.T) {
	auth := newDashboardAuth(types.API{Username: "operator", Password: "påss word"})
	for i, tc := range []struct {
		username, password string
		want               bool
	}{
		{"operator", "påss word", true},
		{"operatoR", "påss word", false},
		{"operator", "påss worD", false},
		{"operator2", "påss word", false},
		{"operator", "påss word ", false},
		{"operator", "påss wor", false},
	} {
		if got := auth.matches(tc.username, tc.password); got != tc.want {
			t.Errorf("case %d: credential match = %t, want %t", i, got, tc.want)
		}
	}
}

func TestDashboardSessionLifetime(t *testing.T) {
	api := types.API{Username: "operator", Password: "sample"}
	auth := newDashboardAuth(api)
	start := time.Now().Add(-2 * time.Hour)
	auth.failures, auth.resetAt = 5, start.Add(time.Minute)
	if _, code := auth.authenticate(api.Username, api.Password, start); code != http.StatusTooManyRequests {
		t.Error("expected a temporary limit after failed sign-ins")
	}
	token, code := auth.authenticate(api.Username, api.Password, start.Add(time.Minute))
	if code != http.StatusOK || token == "" {
		t.Fatal("expected sign-in after the limit reset")
	}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequestWithContext(t.Context(), http.MethodGet, testOrigin+"/", http.NoBody)
	c.Request.AddCookie(&http.Cookie{Name: sessionCookie, Value: token})
	if auth.signedIn(c) {
		t.Error("expired session accepted")
	}
}
