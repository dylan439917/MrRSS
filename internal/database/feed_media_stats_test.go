package database_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	dbpkg "MrRSS/internal/database"
	"MrRSS/internal/models"
)

func addFeedForStats(t *testing.T, db *dbpkg.DB, url string) int64 {
	t.Helper()
	id, err := db.AddFeed(&models.Feed{Title: url, URL: url})
	if err != nil {
		t.Fatalf("AddFeed(%s): %v", url, err)
	}
	return id
}

func TestGetFeedMediaStats(t *testing.T) {
	db := setupTestDB(t)
	podcast := addFeedForStats(t, db, "https://example.com/podcast.xml")
	channel := addFeedForStats(t, db, "https://example.com/videos.xml")
	empty := addFeedForStats(t, db, "https://example.com/empty.xml")

	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	save := func(feedID int64, n int, audio, video string, offset time.Duration) {
		t.Helper()
		a := &models.Article{
			FeedID:      feedID,
			Title:       fmt.Sprintf("item %d", n),
			URL:         fmt.Sprintf("https://example.com/%d/%d", feedID, n),
			AudioURL:    audio,
			VideoURL:    video,
			PublishedAt: base.Add(offset),
		}
		if err := db.SaveArticle(a); err != nil {
			t.Fatalf("SaveArticle: %v", err)
		}
	}

	// The podcast's oldest articles have no audio; only the newest
	// FeedMediaStatsSample articles are counted.
	for i := 0; i < 10; i++ {
		save(podcast, i, "", "", time.Duration(i)*time.Minute)
	}
	for i := 0; i < dbpkg.FeedMediaStatsSample; i++ {
		save(podcast, 100+i, "https://example.com/a.mp3", "", time.Hour+time.Duration(i)*time.Minute)
	}
	save(channel, 1, "", "https://www.youtube.com/watch?v=x", 0)
	save(channel, 2, "", "", time.Minute)

	stats, err := db.GetFeedMediaStats(context.Background())
	if err != nil {
		t.Fatalf("GetFeedMediaStats: %v", err)
	}

	if got, want := stats[podcast], (dbpkg.FeedMediaStats{Sampled: dbpkg.FeedMediaStatsSample, Audio: dbpkg.FeedMediaStatsSample}); got != want {
		t.Errorf("podcast stats = %+v, want %+v", got, want)
	}
	if got, want := stats[channel], (dbpkg.FeedMediaStats{Sampled: 2, Video: 1}); got != want {
		t.Errorf("channel stats = %+v, want %+v", got, want)
	}
	if _, ok := stats[empty]; ok {
		t.Errorf("feed without articles should be absent, got %+v", stats[empty])
	}
}

func TestGetFeedMediaStatsHonoursCancellation(t *testing.T) {
	db := setupTestDB(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := db.GetFeedMediaStats(ctx); err == nil {
		t.Fatal("expected an error for a cancelled context")
	}
}
