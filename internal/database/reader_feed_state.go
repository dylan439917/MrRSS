package database

import (
	"database/sql"
	"fmt"
	"time"
)

// Remote states of synced feeds. A feed that left the server's subscription
// list is not deleted here: its articles, favorites and reading history stay
// until the user removes it. The table is additive: older versions of MrRSS
// ignore it, and dropping it only forgets these marks (the next sync sets
// them again).
const (
	// ReaderFeedHidden is still subscribed on the server but left out of its
	// subscription list (FreshRSS's "hidden" priority).
	ReaderFeedHidden = "hidden"
	// ReaderFeedRemoved is no longer subscribed on the server: absent from
	// both the subscription list and the OPML export.
	ReaderFeedRemoved = "removed"
)

func migrateReaderFeedStates(db *sql.DB) error {
	_, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS reader_feed_remote_state (
			feed_id INTEGER PRIMARY KEY,
			provider TEXT NOT NULL,
			state TEXT NOT NULL,
			checked_at INTEGER NOT NULL
		);
	`)
	if err != nil {
		return fmt.Errorf("create reader feed state table: %w", err)
	}
	return nil
}

// SetReaderFeedRemoteState records a synced feed's state on the server; an
// empty state means it is subscribed normally.
func (db *DB) SetReaderFeedRemoteState(provider string, feedID int64, state string) error {
	db.WaitForReady()
	var err error
	if state == "" {
		_, err = db.Exec(`DELETE FROM reader_feed_remote_state WHERE feed_id = ?`, feedID)
	} else {
		_, err = db.Exec(`INSERT INTO reader_feed_remote_state (feed_id, provider, state, checked_at) VALUES (?, ?, ?, ?)
			ON CONFLICT(feed_id) DO UPDATE SET provider = excluded.provider, state = excluded.state, checked_at = excluded.checked_at`,
			feedID, provider, state, time.Now().Unix())
	}
	if err != nil {
		return fmt.Errorf("record feed state: %w", err)
	}
	return nil
}

// ReaderFeedRemoteStates returns the recorded states by feed ID; an empty
// provider returns those of every account.
func (db *DB) ReaderFeedRemoteStates(provider string) (map[int64]string, error) {
	db.WaitForReady()
	rows, err := db.Query(`SELECT feed_id, state FROM reader_feed_remote_state WHERE ? = '' OR provider = ?`, provider, provider)
	if err != nil {
		return nil, fmt.Errorf("read feed states: %w", err)
	}
	defer rows.Close()
	states := map[int64]string{}
	for rows.Next() {
		var id int64
		var state string
		if err := rows.Scan(&id, &state); err != nil {
			return nil, fmt.Errorf("read feed state: %w", err)
		}
		states[id] = state
	}
	return states, rows.Err()
}
