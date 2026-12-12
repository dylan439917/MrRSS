package feed

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"MrRSS/internal/freshrss"
	"MrRSS/internal/handlers/core"
	"MrRSS/internal/models"
)

func TestUnsubscribeKeepsTheFeedWhenTheServerCannotBeReached(t *testing.T) {
	h, synced, _ := syncedFeedHandler(t)
	w := post(t, HandleUnsubscribeSyncedFeed, h, "/api/reader/feeds/unsubscribe?feed_id="+strconv.FormatInt(synced, 10), nil)
	if w.Code != http.StatusBadGateway || reason(t, w) != "unreachable" {
		t.Fatalf("status %d, body %s", w.Code, w.Body.String())
	}
	if _, err := h.DB.GetFeedByID(synced); err != nil {
		t.Fatal("the feed was deleted although nothing was confirmed")
	}
}

func TestUnsubscribeRefusesLocalFeedsAndRunningSyncs(t *testing.T) {
	h, synced, local := syncedFeedHandler(t)
	w := post(t, HandleUnsubscribeSyncedFeed, h, "/api/reader/feeds/unsubscribe?feed_id="+strconv.FormatInt(local, 10), nil)
	if w.Code != http.StatusBadRequest || reason(t, w) != "invalid_request" {
		t.Fatalf("local feed: status %d, body %s", w.Code, w.Body.String())
	}
	release, ok := freshrss.AcquireSync(h.DB, "freshrss")
	if !ok {
		t.Fatal("could not take the sync lock")
	}
	defer release()
	w = post(t, HandleUnsubscribeSyncedFeed, h, "/api/reader/feeds/unsubscribe?feed_id="+strconv.FormatInt(synced, 10), nil)
	if w.Code != http.StatusConflict || reason(t, w) != "sync_running" {
		t.Fatalf("during a sync: status %d, body %s", w.Code, w.Body.String())
	}
}

func TestSyncedCategoryChangesNeedOneAccount(t *testing.T) {
	h, _, _ := syncedFeedHandler(t)
	if _, err := h.DB.AddFeed(&models.Feed{Title: "Local in Tech", URL: "https://local2.example/rss", Category: "Tech"}); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		handler  func(*core.Handler, http.ResponseWriter, *http.Request)
		category string
		want     string
	}{
		{HandleRenameSyncedCategory, "Tech", "mixed_category"},
		{HandleDeleteSyncedCategory, "Tech", "mixed_category"},
		{HandleDeleteSyncedCategory, "Mine", "mixed_category"},
		{HandleRenameSyncedCategory, "Nowhere", "not_found"},
	} {
		w := post(t, c.handler, h, "/api/reader/categories/x", map[string]string{"category": c.category, "name": "New"})
		if w.Code != http.StatusBadRequest || reason(t, w) != c.want {
			t.Fatalf("%s: status %d, body %s", c.category, w.Code, w.Body.String())
		}
	}
}

func TestFeedListShowsFeedsRemovedOnTheServer(t *testing.T) {
	h, synced, _ := syncedFeedHandler(t)
	if err := h.DB.SetReaderFeedRemoteState("freshrss", synced, "removed"); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	HandleFeeds(h, w, httptest.NewRequest(http.MethodGet, "/api/feeds", nil))
	var feeds []models.Feed
	if err := json.Unmarshal(w.Body.Bytes(), &feeds); err != nil {
		t.Fatal(err)
	}
	for _, feed := range feeds {
		want := ""
		if feed.ID == synced {
			want = "removed"
		}
		if feed.RemoteState != want {
			t.Fatalf("feed %d remote state %q, want %q", feed.ID, feed.RemoteState, want)
		}
	}
	// Removing the local copy forgets the mark.
	if err := h.DB.DeleteFeed(synced); err != nil {
		t.Fatal(err)
	}
	states, _ := h.DB.ReaderFeedRemoteStates("")
	if len(states) != 0 {
		t.Fatalf("marks left behind: %v", states)
	}
}

func TestFeedListMasksAccessKeysOfSyncedFeedsOnly(t *testing.T) {
	h, synced, local := syncedFeedHandler(t)
	keyed := "https://hub.example:8444/twitter/user/x?key=real-secret-key"
	if _, err := h.DB.Exec("UPDATE feeds SET url = ?, link = ? WHERE id = ?", keyed, keyed, synced); err != nil {
		t.Fatal(err)
	}
	localKeyed := "https://local.example/rss?key=local-key-kept"
	if _, err := h.DB.Exec("UPDATE feeds SET url = ? WHERE id = ?", localKeyed, local); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	HandleFeeds(h, w, httptest.NewRequest(http.MethodGet, "/api/feeds", nil))
	if strings.Contains(w.Body.String(), "real-secret-key") {
		t.Fatal("the feed list exposed a synced feed's access key")
	}
	if !strings.Contains(w.Body.String(), "local-key-kept") {
		t.Fatal("a local feed's address must stay editable, so it is not masked")
	}

	// Saving the edit form sends the masked address back: not an address change.
	w = post(t, HandleUpdateFeed, h, "/api/feeds/update", map[string]any{
		"id": synced, "title": "Synced", "url": "https://hub.example:8444/twitter/user/x?key=***", "category": "Tech", "is_image_mode": true,
	})
	if w.Code != http.StatusOK {
		t.Fatalf("masked address refused: %d %s", w.Code, w.Body.String())
	}
	if feed, _ := h.DB.GetFeedByID(synced); feed.URL != keyed {
		t.Fatalf("the stored address changed to %q", feed.URL)
	}
	w = post(t, HandleUpdateFeed, h, "/api/feeds/update", map[string]any{
		"id": synced, "title": "Synced", "url": "https://hub.example:8444/twitter/user/y?key=***", "category": "Tech",
	})
	if w.Code != http.StatusConflict {
		t.Fatalf("a different route must be refused, got %d", w.Code)
	}
}
