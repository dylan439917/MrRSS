package serverauth

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const testToken = "test-token-0123456789"

func TestLoadTokenGeneratesOnceAndKeepsItPrivate(t *testing.T) {
	t.Setenv(TokenEnv, "")
	os.Unsetenv(TokenEnv)
	dir := t.TempDir()

	first, source, generated, err := LoadToken(dir)
	if err != nil || !generated || len(first) < 40 || source != filepath.Join(dir, TokenFile) {
		t.Fatalf("first load: %q %q %v %v", first, source, generated, err)
	}
	info, err := os.Stat(filepath.Join(dir, TokenFile))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("token file mode %v, want 0600", info.Mode().Perm())
	}
	second, _, generated, err := LoadToken(dir)
	if err != nil || generated || second != first {
		t.Fatalf("second load: %q %v %v (want the stored token)", second, generated, err)
	}
}

func TestLoadTokenPrefersTheEnvironmentAndRejectsShortTokens(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(TokenEnv, "  "+testToken+"  ")
	token, source, generated, err := LoadToken(dir)
	if err != nil || token != testToken || generated || !strings.Contains(source, TokenEnv) {
		t.Fatalf("env token: %q %q %v %v", token, source, generated, err)
	}
	if _, err := os.Stat(filepath.Join(dir, TokenFile)); !os.IsNotExist(err) {
		t.Fatal("no token file should be written when the environment sets one")
	}
	t.Setenv(TokenEnv, "short")
	if _, _, _, err := LoadToken(dir); err == nil {
		t.Fatal("a short token must be rejected")
	}
}

func serve(t *testing.T) http.Handler {
	t.Helper()
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("served " + r.URL.Path))
	})
	return New(testToken).Middleware(next)
}

func do(h http.Handler, r *http.Request) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestMiddlewareProtectsTheAPIAndThePage(t *testing.T) {
	h := serve(t)
	cases := []struct {
		name, method, target, auth string
		status                     int
		location                   string
	}{
		{"health check stays public", "GET", "/api/version", "", 200, ""},
		{"API without token", "GET", "/api/settings", "", 401, ""},
		{"API with wrong token", "GET", "/api/settings", "Bearer nope-nope-nope-nope", 401, ""},
		{"API with token", "GET", "/api/settings", "Bearer " + testToken, 200, ""},
		{"scheme is case-insensitive", "GET", "/api/feeds", "bearer " + testToken, 200, ""},
		{"basic auth is not accepted", "GET", "/api/feeds", "Basic " + testToken, 401, ""},
		{"page redirects to sign-in", "GET", "/?view=social", "", 303, "/login?next=%2F%3Fview%3Dsocial"},
		{"assets stay public", "GET", "/assets/index-abc.js", "", 200, ""},
		{"page with token", "GET", "/", "Bearer " + testToken, 200, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(tc.method, tc.target, nil)
			if tc.auth != "" {
				r.Header.Set("Authorization", tc.auth)
			}
			w := do(h, r)
			if w.Code != tc.status {
				t.Fatalf("status %d, want %d (%s)", w.Code, tc.status, w.Body.String())
			}
			if tc.location != "" && w.Header().Get("Location") != tc.location {
				t.Fatalf("location %q, want %q", w.Header().Get("Location"), tc.location)
			}
			if w.Code == 401 && w.Header().Get("WWW-Authenticate") == "" {
				t.Fatal("401 must name the Bearer scheme")
			}
		})
	}
}

func login(h http.Handler, token, next, remote string) *httptest.ResponseRecorder {
	form := url.Values{"token": {token}, "next": {next}}
	r := httptest.NewRequest("POST", "/login", strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.RemoteAddr = remote
	return do(h, r)
}

func TestSignInSetsAStrictCookieThatOpensTheReader(t *testing.T) {
	h := serve(t)
	page := do(h, httptest.NewRequest("GET", "/login?next=/%3Fview%3Dsocial", nil))
	if page.Code != 200 || !strings.Contains(page.Body.String(), `name="next" value="/?view=social"`) {
		t.Fatalf("login page: %d %s", page.Code, page.Body.String())
	}
	if !strings.Contains(page.Header().Get("Content-Security-Policy"), "default-src 'none'") {
		t.Fatal("login page must send a restrictive CSP")
	}

	w := login(h, testToken, "/?view=social", "192.0.2.1:5000")
	if w.Code != 303 || w.Header().Get("Location") != "/?view=social" {
		t.Fatalf("sign-in: %d %q", w.Code, w.Header().Get("Location"))
	}
	cookies := w.Result().Cookies()
	if len(cookies) != 1 || !cookies[0].HttpOnly || cookies[0].SameSite != http.SameSiteStrictMode || cookies[0].MaxAge <= 0 {
		t.Fatalf("cookie: %+v", cookies)
	}
	if strings.Contains(cookies[0].Value, testToken) {
		t.Fatal("the cookie must not contain the token itself")
	}

	r := httptest.NewRequest("GET", "/api/settings", nil)
	r.AddCookie(cookies[0])
	if do(h, r).Code != 200 {
		t.Fatal("the session cookie must open the API")
	}
	other := New("another-token-0123456789").Middleware(http.NotFoundHandler())
	r = httptest.NewRequest("GET", "/api/settings", nil)
	r.AddCookie(cookies[0])
	if do(other, r).Code != 401 {
		t.Fatal("a cookie from another token must be refused")
	}

	out := do(h, httptest.NewRequest("POST", "/logout", nil))
	if out.Code != 303 || out.Result().Cookies()[0].MaxAge >= 0 {
		t.Fatalf("logout: %d %+v", out.Code, out.Result().Cookies())
	}
}

func TestSignInKeepsRedirectsOnThisSite(t *testing.T) {
	h := serve(t)
	for _, next := range []string{"https://evil.example/", "//evil.example/", "/\\evil.example", "/login", "javascript:alert(1)", ""} {
		w := login(h, testToken, next, "192.0.2.2:1")
		if w.Header().Get("Location") != "/" {
			t.Fatalf("next %q redirected to %q", next, w.Header().Get("Location"))
		}
	}
}

func TestSignInIsRateLimitedPerAddress(t *testing.T) {
	g := New(testToken)
	now := time.Unix(1_000_000, 0)
	g.now = func() time.Time { return now }
	h := g.Middleware(http.NotFoundHandler())
	for i := 0; i < maxFailures; i++ {
		if w := login(h, "wrong-token-0123456789", "/", "198.51.100.7:1"); w.Code != 401 {
			t.Fatalf("failure %d: status %d", i, w.Code)
		}
	}
	if w := login(h, testToken, "/", "198.51.100.7:2"); w.Code != 429 {
		t.Fatalf("after %d failures even the right token waits: got %d", maxFailures, w.Code)
	}
	if w := login(h, testToken, "/", "198.51.100.8:1"); w.Code != 303 {
		t.Fatalf("other addresses are not affected: got %d", w.Code)
	}
	now = now.Add(failureWindow + time.Second)
	if w := login(h, testToken, "/", "198.51.100.7:3"); w.Code != 303 {
		t.Fatalf("the limit lifts after the window: got %d", w.Code)
	}
}
