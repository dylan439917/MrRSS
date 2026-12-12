package freshrss

import (
	"context"
	"testing"
	"time"

	"MrRSS/internal/database"
	"MrRSS/internal/models"
)

func newIdentityTestService(t *testing.T) (*BidirectionalSyncService, *database.DB) {
	t.Helper()
	db, err := database.NewDB(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := db.Init(); err != nil {
		t.Fatal(err)
	}
	return NewBidirectionalSyncServiceForProvider("https://reader.example", "reader", "password", "freshrss", db), db
}

func syncedFeeds(t *testing.T, db *database.DB) []models.Feed {
	t.Helper()
	feeds, err := db.GetFeeds()
	if err != nil {
		t.Fatal(err)
	}
	var synced []models.Feed
	for _, feed := range feeds {
		if feed.IsFreshRSSSource {
			synced = append(synced, feed)
		}
	}
	return synced
}

// A favorite on a synced feed: the data the old sync deleted.
func addFavorite(t *testing.T, s *BidirectionalSyncService, db *database.DB, streamID string) {
	t.Helper()
	ctx := context.Background()
	article := Article{ID: "item-1", Title: "Kept", URL: "https://example.org/kept", OriginStreamID: streamID, Published: time.Now()}
	if _, err := s.saveArticlesFromServer(ctx, []Article{article}); err != nil {
		t.Fatal(err)
	}
	saved, err := db.GetArticleByURL(article.URL, "freshrss")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("UPDATE articles SET is_favorite = 1 WHERE id = ?", saved.ID); err != nil {
		t.Fatal(err)
	}
}

func favoriteCount(t *testing.T, db *database.DB, feedID int64) int {
	t.Helper()
	var n int
	if err := db.QueryRow("SELECT COUNT(*) FROM articles WHERE feed_id = ? AND is_favorite = 1", feedID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestSyncedFeedKeepsItsIdentityWhenTheServerChangesItsURL(t *testing.T) {
	s, db := newIdentityTestService(t)
	ctx := context.Background()
	original := []Subscription{{ID: "feed/7", Title: "Blog", URL: "http://blog.example/rss"}}
	if _, err := s.createFeedsFromSubscriptions(ctx, original); err != nil {
		t.Fatal(err)
	}
	addFavorite(t, s, db, "feed/7")
	before := syncedFeeds(t, db)

	moved := []Subscription{{ID: "feed/7", Title: "Blog (new name)", URL: "https://blog.example/feed.xml"}}
	if _, err := s.createFeedsFromSubscriptions(ctx, moved); err != nil {
		t.Fatal(err)
	}
	after := syncedFeeds(t, db)
	if len(after) != 1 || after[0].ID != before[0].ID {
		t.Fatalf("the moved feed must stay the same local feed: before %+v, after %+v", before, after)
	}
	if after[0].URL != "https://blog.example/feed.xml" || after[0].Title != "Blog (new name)" {
		t.Fatalf("url/title not updated: %+v", after[0])
	}
	if favoriteCount(t, db, after[0].ID) != 1 {
		t.Fatal("the favorite must survive the URL change")
	}
}

func TestFeedMissingFromTheServerListIsKeptWithItsArticles(t *testing.T) {
	s, db := newIdentityTestService(t)
	ctx := context.Background()
	subs := []Subscription{
		{ID: "feed/1", Title: "Hidden on the server", URL: "https://a.example/rss"},
		{ID: "feed/2", Title: "Still listed", URL: "https://b.example/rss"},
	}
	if _, err := s.createFeedsFromSubscriptions(ctx, subs); err != nil {
		t.Fatal(err)
	}
	addFavorite(t, s, db, "feed/1")

	// FreshRSS leaves hidden feeds out of subscription/list; a truncated
	// response looks the same.
	if _, err := s.createFeedsFromSubscriptions(ctx, subs[1:]); err != nil {
		t.Fatal(err)
	}
	feeds := syncedFeeds(t, db)
	if len(feeds) != 2 {
		t.Fatalf("no synced feed may be deleted because it is missing from the list: %+v", feeds)
	}
	for _, feed := range feeds {
		if feed.FreshRSSStreamID == "feed/1" && favoriteCount(t, db, feed.ID) != 1 {
			t.Fatal("the favorite of the missing feed must be kept")
		}
	}
}

func TestSyncRecordsTheRemoteIDOfFeedsMatchedByURL(t *testing.T) {
	s, db := newIdentityTestService(t)
	ctx := context.Background()
	// A feed saved by an older version, without the server's ID.
	if _, err := db.AddFeed(&models.Feed{Title: "Legacy", URL: "https://c.example/rss", IsFreshRSSSource: true, SyncProvider: "freshrss"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.createFeedsFromSubscriptions(ctx, []Subscription{{ID: "feed/9", Title: "Legacy", URL: "https://c.example/rss"}}); err != nil {
		t.Fatal(err)
	}
	feeds := syncedFeeds(t, db)
	if len(feeds) != 1 || feeds[0].FreshRSSStreamID != "feed/9" {
		t.Fatalf("remote id not recorded on the existing feed: %+v", feeds)
	}
}
