package database

import (
	"context"
	"log"
)

// GetTotalUnreadCount returns the total number of unread articles.
func (db *DB) GetTotalUnreadCount() (int, error) {
	return db.GetTotalUnreadCountContext(context.Background())
}

// GetTotalUnreadCountContext allows background indicators to stop during shutdown.
func (db *DB) GetTotalUnreadCountContext(ctx context.Context) (int, error) {
	select {
	case <-db.ready:
	case <-ctx.Done():
		return 0, ctx.Err()
	}
	var count int
	err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM articles WHERE is_read = 0 AND is_hidden = 0").Scan(&count)
	if err != nil {
		return 0, err
	}
	return count, nil
}

// GetUnreadCountByFeed returns the number of unread articles for a specific feed.
func (db *DB) GetUnreadCountByFeed(feedID int64) (int, error) {
	db.WaitForReady()
	var count int
	err := db.QueryRow("SELECT COUNT(*) FROM articles WHERE feed_id = ? AND is_read = 0 AND is_hidden = 0", feedID).Scan(&count)
	if err != nil {
		return 0, err
	}
	return count, nil
}

// GetUnreadCountsForAllFeeds returns a map of feed_id to unread count.
func (db *DB) GetUnreadCountsForAllFeeds() (map[int64]int, error) {
	db.WaitForReady()
	rows, err := db.Query(`
		SELECT feed_id, COUNT(*)
		FROM articles
		WHERE is_read = 0 AND is_hidden = 0
		GROUP BY feed_id
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	counts := make(map[int64]int)
	for rows.Next() {
		var feedID int64
		var count int
		if err := rows.Scan(&feedID, &count); err != nil {
			log.Println("Error scanning unread count:", err)
			continue
		}
		counts[feedID] = count
	}
	return counts, rows.Err()
}

// FeedFilterCounts holds, per feed, the article counts behind the sidebar's
// smart lists. A feed without matching articles is absent from a map.
type FeedFilterCounts struct {
	Unread          map[int64]int
	Favorites       map[int64]int
	FavoritesUnread map[int64]int
	ReadLater       map[int64]int
	ReadLaterUnread map[int64]int
	Images          map[int64]int
	ImagesUnread    map[int64]int
}

// GetFilterCountsForAllFeeds counts every smart list in one pass over the
// visible articles.
func (db *DB) GetFilterCountsForAllFeeds(ctx context.Context) (*FeedFilterCounts, error) {
	select {
	case <-db.ready:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	rows, err := db.QueryContext(ctx, `
		SELECT feed_id,
		       SUM(is_read = 0),
		       SUM(is_favorite = 1),
		       SUM(is_favorite = 1 AND is_read = 0),
		       SUM(is_read_later = 1),
		       SUM(is_read_later = 1 AND is_read = 0),
		       SUM(image_url IS NOT NULL AND image_url != ''),
		       SUM(image_url IS NOT NULL AND image_url != '' AND is_read = 0)
		FROM articles
		WHERE is_hidden = 0
		GROUP BY feed_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	counts := &FeedFilterCounts{
		Unread:          map[int64]int{},
		Favorites:       map[int64]int{},
		FavoritesUnread: map[int64]int{},
		ReadLater:       map[int64]int{},
		ReadLaterUnread: map[int64]int{},
		Images:          map[int64]int{},
		ImagesUnread:    map[int64]int{},
	}
	targets := []map[int64]int{
		counts.Unread, counts.Favorites, counts.FavoritesUnread,
		counts.ReadLater, counts.ReadLaterUnread, counts.Images, counts.ImagesUnread,
	}
	for rows.Next() {
		var feedID int64
		values := make([]int, len(targets))
		dest := []interface{}{&feedID}
		for i := range values {
			dest = append(dest, &values[i])
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		for i, value := range values {
			if value > 0 {
				targets[i][feedID] = value
			}
		}
	}
	return counts, rows.Err()
}
