package feed_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"MrRSS/internal/database"
	fh "MrRSS/internal/handlers/feed"
	"MrRSS/internal/models"
)

func TestHandleFeedMediaStats(t *testing.T) {
	h := setupHandler(t)
	feedID, err := h.DB.AddFeed(&models.Feed{Title: "pod", URL: "http://x/pod"})
	if err != nil {
		t.Fatalf("add feed: %v", err)
	}
	if err := h.DB.SaveArticle(&models.Article{
		FeedID: feedID, Title: "ep", URL: "http://x/ep", AudioURL: "http://x/ep.mp3", PublishedAt: time.Now(),
	}); err != nil {
		t.Fatalf("save article: %v", err)
	}

	w := httptest.NewRecorder()
	fh.HandleFeedMediaStats(h, w, httptest.NewRequest(http.MethodGet, "/api/feeds/media-stats", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	var body map[string]database.FeedMediaStats
	if err := json.NewDecoder(w.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	key := func(id int64) string { b, _ := json.Marshal(id); return string(b) }(feedID)
	if got := body[key]; got.Sampled != 1 || got.Audio != 1 || got.Video != 0 {
		t.Fatalf("stats for feed %s = %+v", key, got)
	}
}

func TestHandleFeedMediaStatsRejectsOtherMethods(t *testing.T) {
	h := setupHandler(t)
	w := httptest.NewRecorder()
	fh.HandleFeedMediaStats(h, w, httptest.NewRequest(http.MethodPost, "/api/feeds/media-stats", nil))
	if w.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405", w.Code)
	}
}
