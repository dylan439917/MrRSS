// Package serverauth protects the server-mode API with an access token.
//
// Scripts send the token as "Authorization: Bearer <token>". Browsers sign in
// once on /login and then carry an HttpOnly, SameSite=Strict cookie derived
// from the token, so every request the reader makes (including images loaded
// through the media proxy) is authenticated without changing the frontend.
package serverauth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"html"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	// TokenEnv names the environment variable that sets the token.
	TokenEnv = "MRRSS_API_TOKEN"
	// TokenFile is the file in the data directory that holds a generated token.
	TokenFile = "api_token"

	minTokenLength = 16
	cookieName     = "mrrss_session"
	cookieMaxAge   = 30 * 24 * time.Hour

	// Failed sign-ins allowed per client address within failureWindow.
	maxFailures   = 10
	failureWindow = 10 * time.Minute
)

// LoadToken returns the access token: the MRRSS_API_TOKEN environment
// variable if set, otherwise the token stored in dataDir, which is created
// with a random value the first time. generated reports a new token.
func LoadToken(dataDir string) (token string, source string, generated bool, err error) {
	if value, ok := os.LookupEnv(TokenEnv); ok {
		value = strings.TrimSpace(value)
		if len(value) < minTokenLength {
			return "", "", false, fmt.Errorf("%s must be at least %d characters", TokenEnv, minTokenLength)
		}
		return value, "environment variable " + TokenEnv, false, nil
	}

	path := filepath.Join(dataDir, TokenFile)
	if data, err := os.ReadFile(path); err == nil {
		value := strings.TrimSpace(string(data))
		if len(value) < minTokenLength {
			return "", "", false, fmt.Errorf("%s holds a token shorter than %d characters", path, minTokenLength)
		}
		return value, path, false, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", "", false, fmt.Errorf("read %s: %w", path, err)
	}

	random := make([]byte, 32)
	if _, err := rand.Read(random); err != nil {
		return "", "", false, fmt.Errorf("generate access token: %w", err)
	}
	value := base64.RawURLEncoding.EncodeToString(random)
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return "", "", false, fmt.Errorf("create %s: %w", path, err)
	}
	if _, err := file.WriteString(value + "\n"); err != nil {
		file.Close()
		return "", "", false, fmt.Errorf("write %s: %w", path, err)
	}
	if err := file.Close(); err != nil {
		return "", "", false, fmt.Errorf("write %s: %w", path, err)
	}
	return value, path, true, nil
}

// Guard checks requests against one access token.
type Guard struct {
	token   []byte
	session []byte
	now     func() time.Time

	mu       sync.Mutex
	failures map[string][]time.Time
}

// New returns a Guard for the token.
func New(token string) *Guard {
	mac := hmac.New(sha256.New, []byte(token))
	mac.Write([]byte("mrrss-session-v1"))
	return &Guard{
		token:    []byte(token),
		session:  []byte(base64.RawURLEncoding.EncodeToString(mac.Sum(nil))),
		now:      time.Now,
		failures: map[string][]time.Time{},
	}
}

func equal(a, b []byte) bool {
	return len(a) == len(b) && subtle.ConstantTimeCompare(a, b) == 1
}

// Authorized reports whether the request carries the token or a session cookie.
func (g *Guard) Authorized(r *http.Request) bool {
	if header := r.Header.Get("Authorization"); header != "" {
		scheme, value, found := strings.Cut(header, " ")
		if found && strings.EqualFold(scheme, "Bearer") && equal([]byte(strings.TrimSpace(value)), g.token) {
			return true
		}
	}
	if cookie, err := r.Cookie(cookieName); err == nil && equal([]byte(cookie.Value), g.session) {
		return true
	}
	return false
}

// Middleware requires the token for the API and the reader's page. The
// health check (/api/version), the sign-in page and static assets stay public:
// the assets are the application's own code and hold no data.
func (g *Guard) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/version":
			next.ServeHTTP(w, r)
			return
		case "/login":
			g.serveLogin(w, r)
			return
		case "/logout":
			g.serveLogout(w, r)
			return
		}
		if g.Authorized(r) {
			next.ServeHTTP(w, r)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/") {
			w.Header().Set("WWW-Authenticate", `Bearer realm="MrRSS"`)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"authentication required"}`))
			return
		}
		if isPage(r) {
			http.Redirect(w, r, "/login?next="+url.QueryEscape(r.URL.RequestURI()), http.StatusSeeOther)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// isPage reports a request for the reader's HTML page rather than an asset.
func isPage(r *http.Request) bool {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		return false
	}
	return r.URL.Path == "/" || r.URL.Path == "/index.html" || !strings.Contains(filepath.Base(r.URL.Path), ".")
}

func clientAddress(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func (g *Guard) recentFailures(address string) []time.Time {
	cutoff := g.now().Add(-failureWindow)
	kept := g.failures[address][:0]
	for _, at := range g.failures[address] {
		if at.After(cutoff) {
			kept = append(kept, at)
		}
	}
	if len(kept) == 0 {
		delete(g.failures, address)
	} else {
		g.failures[address] = kept
	}
	return kept
}

// safeNext keeps redirects after sign-in on this site.
func safeNext(next string) string {
	if !strings.HasPrefix(next, "/") || strings.HasPrefix(next, "//") || strings.HasPrefix(next, "/\\") ||
		strings.HasPrefix(next, "/login") || strings.HasPrefix(next, "/logout") {
		return "/"
	}
	return next
}

func secureRequest(r *http.Request) bool {
	return r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

func (g *Guard) serveLogin(w http.ResponseWriter, r *http.Request) {
	next := safeNext(r.URL.Query().Get("next"))
	switch r.Method {
	case http.MethodGet, http.MethodHead:
		if g.Authorized(r) {
			http.Redirect(w, r, next, http.StatusSeeOther)
			return
		}
		writeLoginPage(w, http.StatusOK, next, "")
	case http.MethodPost:
		address := clientAddress(r)
		g.mu.Lock()
		blocked := len(g.recentFailures(address)) >= maxFailures
		g.mu.Unlock()
		if blocked {
			w.Header().Set("Retry-After", fmt.Sprint(int(failureWindow.Seconds())))
			writeLoginPage(w, http.StatusTooManyRequests, next,
				"Too many attempts. Try again in a few minutes. / 尝试次数过多，请几分钟后再试。")
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
		if err := r.ParseForm(); err != nil {
			writeLoginPage(w, http.StatusBadRequest, next, "Invalid request. / 请求无效。")
			return
		}
		if next = safeNext(r.PostForm.Get("next")); !equal([]byte(strings.TrimSpace(r.PostForm.Get("token"))), g.token) {
			g.mu.Lock()
			g.failures[address] = append(g.recentFailures(address), g.now())
			g.mu.Unlock()
			writeLoginPage(w, http.StatusUnauthorized, next, "Wrong access token. / 访问令牌不正确。")
			return
		}
		g.mu.Lock()
		delete(g.failures, address)
		g.mu.Unlock()
		http.SetCookie(w, &http.Cookie{
			Name:     cookieName,
			Value:    string(g.session),
			Path:     "/",
			MaxAge:   int(cookieMaxAge.Seconds()),
			HttpOnly: true,
			Secure:   secureRequest(r),
			SameSite: http.SameSiteStrictMode,
		})
		http.Redirect(w, r, next, http.StatusSeeOther)
	default:
		w.Header().Set("Allow", "GET, POST")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (g *Guard) serveLogout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: cookieName, Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, Secure: secureRequest(r), SameSite: http.SameSiteStrictMode,
	})
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

func writeLoginPage(w http.ResponseWriter, status int, next, message string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Security-Policy",
		"default-src 'none'; style-src 'unsafe-inline'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.WriteHeader(status)
	alert := ""
	if message != "" {
		alert = `<p class="error" role="alert">` + html.EscapeString(message) + `</p>`
	}
	_, _ = fmt.Fprintf(w, loginPage, alert, html.EscapeString(next), TokenEnv, TokenFile)
}

const loginPage = `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="robots" content="noindex">
<title>Sign in · MrRSS</title>
<style>
  :root { color-scheme: light dark; font-family: system-ui, -apple-system, "Segoe UI", sans-serif; }
  body { margin: 0; min-height: 100vh; display: grid; place-items: center; background: #f5f5f7; color: #1d1d1f; }
  main { width: min(24rem, calc(100vw - 2rem)); padding: 2rem; border-radius: 16px; background: #fff;
         box-shadow: 0 10px 30px rgb(0 0 0 / 8%%); }
  h1 { margin: 0 0 .25rem; font-size: 1.25rem; }
  p { margin: .25rem 0 1rem; font-size: .875rem; line-height: 1.5; color: #6e6e73; }
  label { display: block; margin-bottom: .375rem; font-size: .875rem; font-weight: 600; }
  input { box-sizing: border-box; width: 100%%; padding: .625rem .75rem; border: 1px solid #d2d2d7; border-radius: 10px;
          font: inherit; background: transparent; color: inherit; }
  input:focus { outline: 2px solid #0a84ff; outline-offset: 1px; }
  button { width: 100%%; margin-top: 1rem; padding: .625rem; border: 0; border-radius: 10px; background: #0a84ff;
           color: #fff; font: inherit; font-weight: 600; cursor: pointer; }
  .error { padding: .5rem .75rem; border-radius: 8px; background: #fdecea; color: #b3261e; }
  code { font-size: .8125rem; }
  @media (prefers-color-scheme: dark) {
    body { background: #1c1c1e; color: #f5f5f7; }
    main { background: #2c2c2e; box-shadow: none; }
    p { color: #a1a1a6; }
    input { border-color: #48484a; }
    .error { background: #4a1d1a; color: #ffb4ab; }
  }
</style>
</head>
<body>
<main>
  <h1>MrRSS</h1>
  <p>Enter the access token to open this server. / 输入访问令牌以打开此服务器。</p>
  %s
  <form method="post" action="/login">
    <input type="hidden" name="next" value="%s">
    <label for="token">Access token / 访问令牌</label>
    <input id="token" name="token" type="password" autocomplete="current-password" required autofocus>
    <button type="submit">Sign in / 登录</button>
  </form>
  <p>The token is printed when the server starts. It is the <code>%s</code> environment variable, or the
     <code>%s</code> file in the data directory. / 令牌会在服务器启动时打印出来，也可以在环境变量或数据目录的文件中找到。</p>
</main>
</body>
</html>
`
