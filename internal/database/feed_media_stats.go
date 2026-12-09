package database

import (
	"context"
	"fmt"
)

// FeedMediaStatsSample is the number of most recent articles per feed that
// GetFeedMediaStats inspects, so a feed that changes format is reclassified.
const FeedMediaStatsSample = 30

// FeedMediaStats summarises the attachments of a feed's recent articles.
type FeedMediaStats struct {
	Sampled int `json:"sampled"`
	Audio   int `json:"audio"`
	Video   int `json:"video"`
}

// GetFeedMediaStats counts, for every subscribed feed with articles, how many of its most
// recent articles carry an audio or a video attachment.
func (db *DB) GetFeedMediaStats(ctx context.Context) (map[int64]FeedMediaStats, error) {
	select {
	case <-db.ready:
	case <-ctx.Done():
		return nil, ctx.Err()
	}

	// Each feed reads its newest articles from the (feed_id, published_at)
	// index; ranking every article with a window function was ~4x slower on
	// 100k articles.
	rows, err := db.QueryContext(ctx, `
		SELECT f.id,
		       COUNT(*),
		       SUM(CASE WHEN COALESCE(a.audio_url, '') <> '' THEN 1 ELSE 0 END),
		       SUM(CASE WHEN COALESCE(a.video_url, '') <> '' THEN 1 ELSE 0 END)
		FROM feeds f
		JOIN articles a ON a.id IN (
			SELECT r.id FROM articles r
			WHERE r.feed_id = f.id
			ORDER BY r.published_at DESC, r.id DESC
			LIMIT ?
		)
		GROUP BY f.id`, FeedMediaStatsSample)
	if err != nil {
		return nil, fmt.Errorf("query feed media stats: %w", err)
	}
	defer rows.Close()

	stats := make(map[int64]FeedMediaStats)
	for rows.Next() {
		var feedID int64
		var s FeedMediaStats
		if err := rows.Scan(&feedID, &s.Sampled, &s.Audio, &s.Video); err != nil {
			return nil, fmt.Errorf("scan feed media stats: %w", err)
		}
		stats[feedID] = s
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate feed media stats: %w", err)
	}
	return stats, nil
}
