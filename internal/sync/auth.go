package sync

import (
	"crypto/rand"
	"crypto/subtle"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/bakito/adguardhome-sync/internal/types"
)

const sessionCookie = "agh_sync_session"

type dashboardAuth struct {
	api     types.API
	origins http.CrossOriginProtection

	mu       sync.Mutex
	sessions map[string]time.Time
	failures int
	resetAt  time.Time
}

func newDashboardAuth(api types.API) *dashboardAuth {
	return &dashboardAuth{
		api:      api,
		sessions: make(map[string]time.Time),
	}
}

func (a *dashboardAuth) protect(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Referrer-Policy", "same-origin")
	if c.FullPath() == "/" || c.FullPath() == "/login" {
		c.Header("Content-Security-Policy",
			"default-src 'self'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'; object-src 'none'")
	}
	if a.origins.Check(c.Request) != nil {
		c.AbortWithStatus(http.StatusForbidden)
	}
}

// A relative Location preserves the public path when a proxy strips a prefix.
func redirect(c *gin.Context, target string) {
	c.Header("Location", target)
	c.AbortWithStatus(http.StatusSeeOther)
}

func (a *dashboardAuth) signedIn(c *gin.Context) bool {
	token, err := c.Cookie(sessionCookie)
	if err != nil {
		return false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return time.Now().Before(a.sessions[token])
}

func (a *dashboardAuth) requireSession(c *gin.Context) {
	if a.signedIn(c) {
		c.Set("signedIn", true)
		return
	}
	if c.FullPath() == "/" {
		redirect(c, "login")
	} else {
		c.AbortWithStatus(http.StatusUnauthorized)
	}
}

func (a *dashboardAuth) requireAPI(c *gin.Context) {
	if a.signedIn(c) {
		return
	}
	// Dashboard fetches use only the session, even if a browser cached old
	// Basic credentials. Keep the challenge for non-browser API clients.
	if c.GetHeader("X-Requested-With") != "fetch" {
		if user, password, ok := c.Request.BasicAuth(); ok && a.matches(user, password) {
			return
		}
		if c.GetHeader("Sec-Fetch-Mode") == "" && !strings.Contains(c.GetHeader("Accept"), "text/html") {
			c.Header("WWW-Authenticate", `Basic realm="Authorization Required"`)
		}
	}
	c.AbortWithStatus(http.StatusUnauthorized)
}

func (a *dashboardAuth) matches(username, password string) bool {
	// Compare both fields at their configured lengths, even on a length mismatch.
	equal := func(input, expected string) bool {
		buf := make([]byte, len(expected))
		copy(buf, input)
		return subtle.ConstantTimeCompare(buf, []byte(expected)) == 1 && len(input) == len(expected)
	}
	userOK := equal(username, a.api.Username)
	passwordOK := equal(password, a.api.Password)
	return userOK && passwordOK
}

// Cookie Path defaults to the directory containing both login and logout,
// including any external path prefix.
func setSession(c *gin.Context, token string, maxAge int) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name: sessionCookie, Value: token, MaxAge: maxAge,
		HttpOnly: true, SameSite: http.SameSiteLaxMode,
		Secure: c.Request.TLS != nil || strings.EqualFold(c.GetHeader("X-Forwarded-Proto"), "https"),
	})
}

func (a *dashboardAuth) login(c *gin.Context) {
	if a.signedIn(c) {
		redirect(c, "./")
		return
	}
	render := func(code int, message string) {
		c.HTML(code, "login.html", gin.H{"DarkMode": a.api.DarkMode, "Error": message})
	}
	if c.Request.Method == http.MethodGet {
		render(http.StatusOK, "")
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16<<10)
	if c.ContentType() != "application/x-www-form-urlencoded" || c.Request.ParseForm() != nil {
		c.AbortWithStatus(http.StatusBadRequest)
		return
	}

	form := c.Request.PostForm
	token, status := a.authenticate(form.Get("username"), form.Get("password"), time.Now())
	switch status {
	case http.StatusTooManyRequests:
		c.Header("Retry-After", "60")
		render(status, "Too many sign-in attempts. Try again in a minute.")
	case http.StatusUnauthorized:
		render(status, "Incorrect username or password.")
	default:
		setSession(c, token, 0)
		redirect(c, "./")
	}
}

func (a *dashboardAuth) authenticate(username, password string, now time.Time) (string, int) {
	a.mu.Lock()
	defer a.mu.Unlock()

	// Limit failed submissions for the single configured account.
	if !now.Before(a.resetAt) {
		a.failures = 0
		a.resetAt = now.Add(time.Minute)
	}
	if a.failures >= 5 {
		return "", http.StatusTooManyRequests
	}
	if !a.matches(username, password) {
		a.failures++
		return "", http.StatusUnauthorized
	}
	a.failures = 0

	// Bound the in-memory store, reclaiming expired sessions on each sign-in.
	var oldest string
	for token, expires := range a.sessions {
		if !now.Before(expires) {
			delete(a.sessions, token)
		} else if oldest == "" || expires.Before(a.sessions[oldest]) {
			oldest = token
		}
	}
	if len(a.sessions) >= 64 {
		delete(a.sessions, oldest)
	}
	token := rand.Text()
	a.sessions[token] = now.Add(time.Hour)
	return token, http.StatusOK
}

func (a *dashboardAuth) logout(c *gin.Context) {
	token, _ := c.Cookie(sessionCookie)
	a.mu.Lock()
	delete(a.sessions, token)
	a.mu.Unlock()
	setSession(c, "", -1)
	redirect(c, "login")
}
