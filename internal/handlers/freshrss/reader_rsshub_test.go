package freshrss

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"MrRSS/internal/database"
	"MrRSS/internal/handlers/core"
)

const testRSSHubKey = "hk-access-key-123"

// rsshubAccount sets up a FreshRSS account and an RSSHub instance answering
// status for every route; the returned function lists the feed addresses
// FreshRSS was asked to subscribe to.
func rsshubAccount(t *testing.T, rsshubStatus int, rsshubEnabled bool) (*core.Handler, func() []string) {
	t.Helper()
	db, err := database.NewDB(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := db.Init(); err != nil {
		t.Fatal(err)
	}
	hub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("key") != testRSSHubKey {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.WriteHeader(rsshubStatus)
	}))
	t.Cleanup(hub.Close)

	var mu sync.Mutex
	var subscribed []string
	var subs []map[string]any
	reader := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		_ = r.ParseForm()
		switch path := strings.TrimPrefix(r.URL.Path, "/api/greader.php"); {
		case path == "/accounts/ClientLogin":
			fmt.Fprint(w, "SID=x\nAuth=reader/abc\n")
		case path == "/reader/api/0/token":
			fmt.Fprint(w, "token")
		case path == "/reader/api/0/subscription/list":
			_ = json.NewEncoder(w).Encode(map[string]any{"subscriptions": subs})
		case path == "/reader/api/0/subscription/edit":
			feedURL := strings.TrimPrefix(r.PostForm.Get("s"), "feed/")
			subscribed = append(subscribed, feedURL)
			subs = append(subs, map[string]any{"id": "feed/7", "title": "Route", "url": feedURL,
				"categories": []map[string]string{{"id": "user/-/label/Uncategorized", "label": "Uncategorized"}}})
			fmt.Fprint(w, "OK")
		case path == "/reader/api/0/tag/list":
			fmt.Fprint(w, `{"tags":[]}`)
		default:
			fmt.Fprint(w, `{"items":[]}`)
		}
	}))
	t.Cleanup(reader.Close)

	settings := map[string]string{
		"freshrss_enabled": "true", "freshrss_server_url": reader.URL, "freshrss_username": "reader",
		"rsshub_enabled": fmt.Sprint(rsshubEnabled), "rsshub_endpoint": hub.URL + "/",
	}
	for key, value := range settings {
		if err := db.SetSetting(key, value); err != nil {
			t.Fatal(err)
		}
	}
	for key, value := range map[string]string{"freshrss_api_password": "secret", "rsshub_api_key": testRSSHubKey} {
		if err := db.SetEncryptedSetting(key, value); err != nil {
			t.Fatal(err)
		}
	}
	return &core.Handler{DB: db}, func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), subscribed...)
	}
}

// keepRetryAway stops the delayed article pull from running during a test.
func keepRetryAway(t *testing.T) {
	previous := firstArticlesRetry
	firstArticlesRetry = time.Hour
	t.Cleanup(func() { firstArticlesRetry = previous })
}

func addRemote(t *testing.T, h *core.Handler, address string) (int, string) {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"account": "freshrss", "url": address})
	w := httptest.NewRecorder()
	HandleAddReaderSubscription(h, w, httptest.NewRequest(http.MethodPost, "/api/reader/subscriptions", bytes.NewReader(body)))
	var reply struct {
		Reason string `json:"reason"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &reply)
	return w.Code, reply.Reason
}

func TestRSSHubRouteIsAddedWithItsFullAddress(t *testing.T) {
	keepRetryAway(t)
	h, subscribed := rsshubAccount(t, http.StatusOK, true)
	if code, reason := addRemote(t, h, "rsshub://twitter/user/example"); code != http.StatusOK {
		t.Fatalf("status %d (%s)", code, reason)
	}
	got := subscribed()
	if len(got) != 1 || !strings.HasSuffix(got[0], "/twitter/user/example?key="+testRSSHubKey) || strings.Contains(got[0], "//twitter") {
		t.Fatalf("FreshRSS was asked for %q", got)
	}
	// The local copy keeps the server's address and ID.
	var url, stream string
	if err := h.DB.QueryRow("SELECT url, freshrss_stream_id FROM feeds WHERE is_freshrss_source = 1").Scan(&url, &stream); err != nil {
		t.Fatal(err)
	}
	if url != got[0] || stream != "feed/7" {
		t.Fatalf("local copy %q %q", url, stream)
	}
}

func TestRSSHubRouteRefusals(t *testing.T) {
	for name, c := range map[string]struct {
		status  int
		enabled bool
		address string
		want    string
	}{
		"RSSHub off":    {http.StatusOK, false, "rsshub://twitter/user/example", "rsshub_disabled"},
		"no such route": {http.StatusNotFound, true, "rsshub://nope/route", "rsshub_route_not_found"},
		"key refused":   {http.StatusForbidden, true, "rsshub://twitter/user/example", "rsshub_denied"},
		"empty route":   {http.StatusOK, true, "rsshub://", "invalid_url"},
	} {
		t.Run(name, func(t *testing.T) {
			h, subscribed := rsshubAccount(t, c.status, c.enabled)
			if code, reason := addRemote(t, h, c.address); code != http.StatusBadRequest || reason != c.want {
				t.Fatalf("status %d reason %q, want 400 %q", code, reason, c.want)
			}
			if len(subscribed()) != 0 {
				t.Fatal("FreshRSS was asked to subscribe")
			}
		})
	}
}

func TestRSSHubUnreachableFromHereIsLeftToTheServerWithoutLoggingTheKey(t *testing.T) {
	keepRetryAway(t)
	h, subscribed := rsshubAccount(t, http.StatusOK, true)
	if err := h.DB.SetSetting("rsshub_endpoint", "http://127.0.0.1:9"); err != nil {
		t.Fatal(err)
	}
	var logs bytes.Buffer
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	if code, reason := addRemote(t, h, "rsshub://twitter/user/example"); code != http.StatusOK {
		t.Fatalf("status %d (%s)", code, reason)
	}
	if len(subscribed()) != 1 {
		t.Fatal("the subscription was not sent to FreshRSS")
	}
	if strings.Contains(logs.String(), testRSSHubKey) {
		t.Fatalf("the access key reached the log:\n%s", logs.String())
	}
}
