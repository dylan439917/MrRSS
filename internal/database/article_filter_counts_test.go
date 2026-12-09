package database_test

import (
	"context"
	"fmt"
	"reflect"
	"testing"
	"time"

	dbpkg "MrRSS/internal/database"
	"MrRSS/internal/models"
)

func TestGetFilterCountsForAllFeeds(t *testing.T) {
	db := setupTestDB(t)
	feedA := addFeedForStats(t, db, "https://example.com/a.xml")
	feedB := addFeedForStats(t, db, "https://example.com/b.xml")
	addFeedForStats(t, db, "https://example.com/empty.xml")

	type article struct {
		feed                                   int64
		read, favorite, readLater, hidden, img bool
	}
	articles := []article{
		{feed: feedA},
		{feed: feedA, read: true},
		{feed: feedA, favorite: true},
		{feed: feedA, favorite: true, read: true, img: true},
		{feed: feedA, readLater: true},
		{feed: feedA, readLater: true, read: true},
		{feed: feedA, img: true},
		{feed: feedA, hidden: true, favorite: true, img: true},
		{feed: feedB, read: true},
		{feed: feedB, img: true, readLater: true},
	}
	for i, a := range articles {
		m := &models.Article{
			FeedID:      a.feed,
			Title:       fmt.Sprintf("item %d", i),
			URL:         fmt.Sprintf("https://example.com/item/%d", i),
			PublishedAt: time.Date(2026, 1, 1, i, 0, 0, 0, time.UTC),
		}
		if a.img {
			m.ImageURL = fmt.Sprintf("https://example.com/%d.jpg", i)
		}
		if err := db.SaveArticle(m); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(
			"UPDATE articles SET is_read = ?, is_favorite = ?, is_read_later = ?, is_hidden = ? WHERE url = ?",
			a.read, a.favorite, a.readLater, a.hidden, m.URL,
		); err != nil {
			t.Fatal(err)
		}
	}

	got, err := db.GetFilterCountsForAllFeeds(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := &dbpkg.FeedFilterCounts{
		Unread:          map[int64]int{feedA: 4, feedB: 1},
		Favorites:       map[int64]int{feedA: 2},
		FavoritesUnread: map[int64]int{feedA: 1},
		ReadLater:       map[int64]int{feedA: 2, feedB: 1},
		ReadLaterUnread: map[int64]int{feedA: 1, feedB: 1},
		Images:          map[int64]int{feedA: 2, feedB: 1},
		ImagesUnread:    map[int64]int{feedA: 1, feedB: 1},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("counts:\n got %+v\nwant %+v", got, want)
	}

	// The unread counts agree with the endpoint the sidebar uses.
	unread, err := db.GetUnreadCountsForAllFeeds()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(unread, got.Unread) {
		t.Fatalf("unread %v, separate query %v", got.Unread, unread)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := db.GetFilterCountsForAllFeeds(ctx); err == nil {
		t.Fatal("expected an error for a cancelled request")
	}
}
