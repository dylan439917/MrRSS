package article_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"
	"time"

	"MrRSS/internal/handlers/article"
	"MrRSS/internal/models"
)

func TestHandleImageGalleryArticlesWithFeedIDs(t *testing.T) {
	h := setupHandler(t)
	defer h.DB.Close()

	// Two ordinary (non image-mode) feeds and one unrelated feed.
	var feeds []int64
	for i := 1; i <= 3; i++ {
		id, err := h.DB.AddFeed(&models.Feed{Title: fmt.Sprintf("F%d", i), URL: fmt.Sprintf("https://example.org/%d", i)})
		if err != nil {
			t.Fatal(err)
		}
		feeds = append(feeds, id)
	}
	now := time.Now()
	articles := []*models.Article{
		{FeedID: feeds[0], Title: "pic-a", URL: "https://example.org/a", ImageURL: "https://img/a", PublishedAt: now},
		{FeedID: feeds[0], Title: "text-only", URL: "https://example.org/t", PublishedAt: now},
		{FeedID: feeds[1], Title: "pic-b", URL: "https://example.org/b", ImageURL: "https://img/b", PublishedAt: now.Add(-time.Minute)},
		{FeedID: feeds[2], Title: "pic-other", URL: "https://example.org/c", ImageURL: "https://img/c", PublishedAt: now},
	}
	if err := h.DB.SaveArticles(context.Background(), articles); err != nil {
		t.Fatal(err)
	}

	get := func(query string) (int, []string) {
		t.Helper()
		w := httptest.NewRecorder()
		article.HandleImageGalleryArticles(h, w, httptest.NewRequest(http.MethodGet, "/api/articles/images?"+query, nil))
		if w.Code != http.StatusOK {
			return w.Code, nil
		}
		var got []models.Article
		if err := json.NewDecoder(w.Body).Decode(&got); err != nil {
			t.Fatalf("decode: %v", err)
		}
		titles := make([]string, 0, len(got))
		for _, a := range got {
			titles = append(titles, a.Title)
		}
		sort.Strings(titles)
		return w.Code, titles
	}

	// Without feed_ids the gallery keeps showing image-mode feeds only.
	if _, titles := get(""); len(titles) != 0 {
		t.Fatalf("default gallery = %v, want none (no image-mode feeds)", titles)
	}

	// With feed_ids: articles with images from exactly those feeds.
	_, titles := get(fmt.Sprintf("feed_ids=%d,%d", feeds[0], feeds[1]))
	if strings.Join(titles, ",") != "pic-a,pic-b" {
		t.Fatalf("feed_ids gallery = %v, want [pic-a pic-b]", titles)
	}

	// feed_ids replaces feed_id and category.
	_, titles = get(fmt.Sprintf("feed_ids=%d&feed_id=%d&category=x", feeds[1], feeds[2]))
	if strings.Join(titles, ",") != "pic-b" {
		t.Fatalf("feed_ids with other filters = %v, want [pic-b]", titles)
	}

	for _, bad := range []string{"feed_ids=abc", "feed_ids=0", "feed_ids=1,,2", "feed_ids=-4"} {
		if code, _ := get(bad); code != http.StatusBadRequest {
			t.Errorf("%s: status %d, want 400", bad, code)
		}
	}
}

func TestGetImageGalleryArticlesForFeedsEmptyList(t *testing.T) {
	h := setupHandler(t)
	defer h.DB.Close()
	got, err := h.DB.GetImageGalleryArticlesForFeeds(nil, false, false, "all", "newest", 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("empty feed list returned %d articles", len(got))
	}
}
