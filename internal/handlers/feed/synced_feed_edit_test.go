package feed

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"MrRSS/internal/database"
	ff "MrRSS/internal/feed"
	"MrRSS/internal/handlers/core"
	"MrRSS/internal/models"
)

func syncedFeedHandler(t *testing.T) (*core.Handler, int64, int64) {
	t.Helper()
	db, err := database.NewDB(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := db.Init(); err != nil {
		t.Fatal(err)
	}
	h := core.NewHandler(db, ff.NewFetcher(db), nil, nil)
	for key, value := range map[string]string{"freshrss_enabled": "true", "freshrss_server_url": "http://127.0.0.1:9", "freshrss_username": "reader"} {
		if err := h.DB.SetSetting(key, value); err != nil {
			t.Fatal(err)
		}
	}
	if err := h.DB.SetEncryptedSetting("freshrss_api_password", "secret"); err != nil {
		t.Fatal(err)
	}
	synced, err := h.DB.AddFeed(&models.Feed{Title: "Synced", URL: "https://synced.example/rss", Category: "Tech",
		IsFreshRSSSource: true, SyncProvider: "freshrss", FreshRSSStreamID: "feed/3"})
	if err != nil {
		t.Fatal(err)
	}
	local, err := h.DB.AddFeed(&models.Feed{Title: "Local", URL: "https://local.example/rss", Category: "Mine"})
	if err != nil {
		t.Fatal(err)
	}
	return h, synced, local
}

func post(t *testing.T, handler func(*core.Handler, http.ResponseWriter, *http.Request), h *core.Handler, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	payload, _ := json.Marshal(body)
	w := httptest.NewRecorder()
	handler(h, w, httptest.NewRequest(http.MethodPost, path, bytes.NewReader(payload)))
	return w
}

func reason(t *testing.T, w *httptest.ResponseRecorder) string {
	t.Helper()
	var body struct {
		Reason string `json:"reason"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &body)
	return body.Reason
}

func TestSyncedFeedAddressCannotBeChanged(t *testing.T) {
	h, synced, _ := syncedFeedHandler(t)
	w := post(t, HandleUpdateFeed, h, "/api/feeds/update", map[string]any{"id": synced, "title": "Synced", "url": "https://other.example/rss", "category": "Tech"})
	if w.Code != http.StatusConflict || reason(t, w) != "url_change_unsupported" {
		t.Fatalf("status %d, body %s", w.Code, w.Body.String())
	}
	feed, _ := h.DB.GetFeedByID(synced)
	if feed.URL != "https://synced.example/rss" {
		t.Fatalf("the address changed locally: %q", feed.URL)
	}
}

func TestSyncedFeedDisplaySettingsChangeWithoutContactingTheServer(t *testing.T) {
	// The server address is unreachable: only local fields may change here.
	h, synced, _ := syncedFeedHandler(t)
	w := post(t, HandleUpdateFeed, h, "/api/feeds/update", map[string]any{
		"id": synced, "title": "Synced", "url": "https://synced.example/rss", "category": "Tech",
		"is_image_mode": true, "article_view_mode": "rendered",
	})
	if w.Code != http.StatusOK {
		t.Fatalf("status %d, body %s", w.Code, w.Body.String())
	}
	var outcome struct {
		State string `json:"sync_state"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &outcome)
	if outcome.State != "synced" {
		t.Fatalf("outcome %s", w.Body.String())
	}
	feed, _ := h.DB.GetFeedByID(synced)
	if !feed.IsImageMode || feed.ArticleViewMode != "rendered" || feed.Title != "Synced" || feed.Category != "Tech" {
		t.Fatalf("feed %+v", feed)
	}
}

func TestSyncedFeedRenameIsQueuedWhenTheServerIsDown(t *testing.T) {
	h, synced, _ := syncedFeedHandler(t)
	w := post(t, HandleUpdateFeed, h, "/api/feeds/update", map[string]any{"id": synced, "title": "Renamed", "url": "https://synced.example/rss", "category": "Tech"})
	if w.Code != http.StatusOK {
		t.Fatalf("status %d, body %s", w.Code, w.Body.String())
	}
	var outcome struct {
		State  string `json:"sync_state"`
		Reason string `json:"reason"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &outcome)
	if outcome.State != "pending" {
		t.Fatalf("an unreachable server must leave the rename pending: %s", w.Body.String())
	}
	feed, _ := h.DB.GetFeedByID(synced)
	if feed.Title != "Renamed" {
		t.Fatalf("the rename must show locally at once: %q", feed.Title)
	}

	// The feed list reports the state.
	list := httptest.NewRecorder()
	HandleFeeds(h, list, httptest.NewRequest(http.MethodGet, "/api/feeds", nil))
	var feeds []models.Feed
	_ = json.Unmarshal(list.Body.Bytes(), &feeds)
	for _, f := range feeds {
		if f.ID == synced && f.SyncState != "pending" {
			t.Fatalf("listed state %q", f.SyncState)
		}
		if f.ID != synced && f.SyncState != "" {
			t.Fatalf("a local feed has a sync state: %+v", f)
		}
	}

	// Discarding puts the server's title back.
	if w := post(t, HandleDiscardSyncedFeedEdit, h, "/api/reader/feed-edits/discard?feed_id="+itoa(synced), nil); w.Code != http.StatusOK {
		t.Fatalf("discard %d %s", w.Code, w.Body.String())
	}
	if feed, _ := h.DB.GetFeedByID(synced); feed.Title != "Synced" {
		t.Fatalf("title after discard %q", feed.Title)
	}
}

func TestDraggingNeverMixesAccountsInACategory(t *testing.T) {
	h, synced, local := syncedFeedHandler(t)
	if w := post(t, HandleReorderFeed, h, "/api/feeds/reorder", map[string]any{"feed_id": local, "category": "Tech", "position": 0}); w.Code != http.StatusConflict || reason(t, w) != "mixed_category" {
		t.Fatalf("local into synced category: %d %s", w.Code, w.Body.String())
	}
	if w := post(t, HandleReorderFeed, h, "/api/feeds/reorder", map[string]any{"feed_id": synced, "category": "Mine", "position": 0}); w.Code != http.StatusConflict {
		t.Fatalf("synced into local category: %d %s", w.Code, w.Body.String())
	}
	feed, _ := h.DB.GetFeedByID(local)
	if feed.Category != "Mine" {
		t.Fatalf("the local feed moved: %q", feed.Category)
	}
}

func itoa(n int64) string {
	b, _ := json.Marshal(n)
	return string(b)
}
