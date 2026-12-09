package database_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	dbpkg "MrRSS/internal/database"
	"MrRSS/internal/models"
)

func durationOf(t *testing.T, db *dbpkg.DB, feedID int64) map[string]int {
	t.Helper()
	articles, err := db.ListArticles(context.Background(), "", []int64{feedID}, "", true, false, false, "newest", "none", 50, 0)
	if err != nil {
		t.Fatalf("ListArticles: %v", err)
	}
	got := map[string]int{}
	for _, a := range articles {
		got[a.Title] = a.Duration
	}
	return got
}

func TestArticleDurationRoundTrip(t *testing.T) {
	db := setupTestDB(t)
	feedID, err := db.AddFeed(&models.Feed{Title: "pod", URL: "https://example.org/pod.xml"})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	ctx := context.Background()
	if err := db.SaveArticles(ctx, []*models.Article{
		{FeedID: feedID, Title: "ep1", URL: "https://example.org/1", Duration: 2525, PublishedAt: now, HasValidPublishedTime: true},
		{FeedID: feedID, Title: "ep2", URL: "https://example.org/2", PublishedAt: now, HasValidPublishedTime: true},
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.SaveArticle(&models.Article{FeedID: feedID, Title: "ep3", URL: "https://example.org/3", Duration: 61, PublishedAt: now}); err != nil {
		t.Fatal(err)
	}
	if got := durationOf(t, db, feedID); got["ep1"] != 2525 || got["ep2"] != 0 || got["ep3"] != 61 {
		t.Fatalf("durations = %v", got)
	}

	// A refresh without a duration keeps the known one; a new value replaces it.
	if err := db.SaveArticles(ctx, []*models.Article{
		{FeedID: feedID, Title: "ep1", URL: "https://example.org/1", PublishedAt: now, HasValidPublishedTime: true},
		{FeedID: feedID, Title: "ep2", URL: "https://example.org/2", Duration: 90, PublishedAt: now, HasValidPublishedTime: true},
	}); err != nil {
		t.Fatal(err)
	}
	if got := durationOf(t, db, feedID); got["ep1"] != 2525 || got["ep2"] != 90 {
		t.Fatalf("durations after refresh = %v", got)
	}

	var id int64
	if err := db.QueryRow(`SELECT id FROM articles WHERE title = 'ep1'`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	single, err := db.GetArticleByID(id)
	if err != nil {
		t.Fatal(err)
	}
	if single.Duration != 2525 {
		t.Fatalf("GetArticleByID duration = %d", single.Duration)
	}
}

// An installation created before the duration column existed upgrades in
// place: the column is added, existing articles keep every field, and running
// the migration again is harmless.
func TestArticleDurationMigrationUpgradesExistingDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.db")

	legacy, err := dbpkg.NewDB(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := legacy.Init(); err != nil {
		t.Fatal(err)
	}
	feedID, err := legacy.AddFeed(&models.Feed{Title: "pod", URL: "https://example.org/pod.xml"})
	if err != nil {
		t.Fatal(err)
	}
	if err := legacy.SaveArticle(&models.Article{
		FeedID: feedID, Title: "old", URL: "https://example.org/old", AudioURL: "https://example.org/old.mp3",
		IsFavorite: true, IsRead: true, OriginalSummary: "<p>notes</p>", PublishedAt: time.Now(),
	}); err != nil {
		t.Fatal(err)
	}
	// Recreate the pre-upgrade table shape.
	if _, err := legacy.Exec(`ALTER TABLE articles DROP COLUMN duration`); err != nil {
		t.Fatalf("drop column: %v", err)
	}
	if err := legacy.Close(); err != nil {
		t.Fatal(err)
	}

	for run := 1; run <= 2; run++ {
		db, err := dbpkg.NewDB(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := db.Init(); err != nil {
			t.Fatalf("Init run %d: %v", run, err)
		}
		var columns int
		if err := db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('articles') WHERE name = 'duration'`).Scan(&columns); err != nil || columns != 1 {
			t.Fatalf("run %d: duration columns = %d, err %v", run, columns, err)
		}
		articles, err := db.ListArticles(context.Background(), "", []int64{feedID}, "", true, false, true, "newest", "none", 10, 0)
		if err != nil {
			t.Fatal(err)
		}
		if len(articles) != 1 {
			t.Fatalf("run %d: articles = %d", run, len(articles))
		}
		a := articles[0]
		if a.Title != "old" || a.AudioURL != "https://example.org/old.mp3" || !a.IsFavorite || !a.IsRead ||
			a.OriginalSummary != "<p>notes</p>" || a.Duration != 0 {
			t.Fatalf("run %d: article changed by migration: %+v", run, a)
		}
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
	}
}
