package database

import (
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// Reader operations are subscription changes made in MrRSS that still have
// to reach the reader server (FreshRSS). One row per feed and kind: a later
// edit replaces the target of an earlier one but keeps its starting point.
//
// The table is additive: older versions of MrRSS ignore it, and dropping it
// only forgets changes that were not yet sent.

// ReaderOperationState is the state of a queued change.
type ReaderOperationState string

const (
	// ReaderOperationPending is waiting to be sent, typically after a network
	// failure; every sync retries it.
	ReaderOperationPending ReaderOperationState = "pending"
	// ReaderOperationFailed was refused by the server, or the server did not
	// apply it. It is not retried until the user asks.
	ReaderOperationFailed ReaderOperationState = "failed"
)

// ReaderFeedEdit changes the title and/or category of a synced feed.
type ReaderFeedEdit struct {
	ID       int64
	Provider string
	FeedID   int64
	RemoteID string // feed/<n>
	// Set* tell which fields the edit changes; the others are left alone.
	SetTitle    bool
	Title       string
	SetCategory bool
	Category    string // server category name; empty for the default category
	// Base* are the server's values when the first unsent edit was made. A
	// server value different from both base and target means the server was
	// changed meanwhile, and the server wins.
	BaseTitle    string
	BaseCategory string
	State        ReaderOperationState
	Attempts     int
	LastError    string
	UpdatedAt    time.Time
}

func migrateReaderOperations(db *sql.DB) error {
	_, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS reader_operation_queue (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			provider TEXT NOT NULL,
			feed_id INTEGER NOT NULL,
			remote_id TEXT NOT NULL,
			operation TEXT NOT NULL,
			set_title BOOLEAN NOT NULL DEFAULT 0,
			title TEXT NOT NULL DEFAULT '',
			set_category BOOLEAN NOT NULL DEFAULT 0,
			category TEXT NOT NULL DEFAULT '',
			base_title TEXT NOT NULL DEFAULT '',
			base_category TEXT NOT NULL DEFAULT '',
			state TEXT NOT NULL DEFAULT 'pending',
			attempts INTEGER NOT NULL DEFAULT 0,
			last_error TEXT NOT NULL DEFAULT '',
			created_at INTEGER NOT NULL,
			updated_at INTEGER NOT NULL,
			UNIQUE(provider, feed_id, operation)
		);
		CREATE INDEX IF NOT EXISTS idx_reader_operation_state ON reader_operation_queue(provider, state);
	`)
	if err != nil {
		return fmt.Errorf("create reader operation queue: %w", err)
	}
	return nil
}

const feedEditOperation = "edit"

// SaveReaderFeedEdit queues an edit. An unsent edit of the same feed is
// merged: fields set by either are kept, the newest values win, and the
// original base values are kept. The merged edit is pending again.
func (db *DB) SaveReaderFeedEdit(edit ReaderFeedEdit) (ReaderFeedEdit, error) {
	db.WaitForReady()
	now := time.Now()
	existing, err := db.GetReaderFeedEdit(edit.Provider, edit.FeedID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return edit, err
	}
	if err == nil {
		edit.BaseTitle, edit.BaseCategory = existing.BaseTitle, existing.BaseCategory
		if !edit.SetTitle && existing.SetTitle {
			edit.SetTitle, edit.Title = true, existing.Title
		}
		if !edit.SetCategory && existing.SetCategory {
			edit.SetCategory, edit.Category = true, existing.Category
		}
	}
	edit.State = ReaderOperationPending
	edit.Attempts = 0
	edit.LastError = ""
	edit.UpdatedAt = now
	_, err = db.Exec(`
		INSERT INTO reader_operation_queue
			(provider, feed_id, remote_id, operation, set_title, title, set_category, category,
			 base_title, base_category, state, attempts, last_error, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0, '', ?, ?)
		ON CONFLICT(provider, feed_id, operation) DO UPDATE SET
			remote_id = excluded.remote_id, set_title = excluded.set_title, title = excluded.title,
			set_category = excluded.set_category, category = excluded.category,
			state = excluded.state, attempts = 0, last_error = '', updated_at = excluded.updated_at`,
		edit.Provider, edit.FeedID, edit.RemoteID, feedEditOperation, edit.SetTitle, edit.Title,
		edit.SetCategory, edit.Category, edit.BaseTitle, edit.BaseCategory, edit.State,
		now.Unix(), now.Unix())
	if err != nil {
		return edit, fmt.Errorf("queue feed edit: %w", err)
	}
	return db.GetReaderFeedEdit(edit.Provider, edit.FeedID)
}

const readerFeedEditColumns = `id, provider, feed_id, remote_id, set_title, title, set_category, category,
	base_title, base_category, state, attempts, last_error, updated_at`

func scanReaderFeedEdit(row interface{ Scan(...any) error }) (ReaderFeedEdit, error) {
	var edit ReaderFeedEdit
	var state string
	var updated int64
	err := row.Scan(&edit.ID, &edit.Provider, &edit.FeedID, &edit.RemoteID, &edit.SetTitle, &edit.Title,
		&edit.SetCategory, &edit.Category, &edit.BaseTitle, &edit.BaseCategory, &state,
		&edit.Attempts, &edit.LastError, &updated)
	edit.State = ReaderOperationState(state)
	edit.UpdatedAt = time.Unix(updated, 0)
	return edit, err
}

// GetReaderFeedEdit returns the unsent edit of a feed, or sql.ErrNoRows.
func (db *DB) GetReaderFeedEdit(provider string, feedID int64) (ReaderFeedEdit, error) {
	db.WaitForReady()
	return scanReaderFeedEdit(db.QueryRow(`SELECT `+readerFeedEditColumns+`
		FROM reader_operation_queue WHERE provider = ? AND feed_id = ? AND operation = ?`,
		provider, feedID, feedEditOperation))
}

// ListReaderFeedEdits returns a provider's unsent edits; with state empty,
// in every state.
func (db *DB) ListReaderFeedEdits(provider string, state ReaderOperationState) ([]ReaderFeedEdit, error) {
	db.WaitForReady()
	query := `SELECT ` + readerFeedEditColumns + ` FROM reader_operation_queue WHERE operation = ?`
	args := []any{feedEditOperation}
	if provider != "" {
		query += ` AND provider = ?`
		args = append(args, provider)
	}
	if state != "" {
		query += ` AND state = ?`
		args = append(args, string(state))
	}
	rows, err := db.Query(query+` ORDER BY updated_at`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var edits []ReaderFeedEdit
	for rows.Next() {
		edit, err := scanReaderFeedEdit(rows)
		if err != nil {
			return nil, err
		}
		edits = append(edits, edit)
	}
	return edits, rows.Err()
}

// MarkReaderFeedEdit records the outcome of an attempt that did not complete.
func (db *DB) MarkReaderFeedEdit(id int64, state ReaderOperationState, lastError string) error {
	db.WaitForReady()
	_, err := db.Exec(`UPDATE reader_operation_queue
		SET state = ?, attempts = attempts + 1, last_error = ?, updated_at = ? WHERE id = ?`,
		string(state), lastError, time.Now().Unix(), id)
	return err
}

// ReaderEditChangedElsewhere is the reason of an edit overtaken by a change
// made on the server (another device or the web interface): the server's
// values are shown, and the user chooses between retrying and discarding.
const ReaderEditChangedElsewhere = "changed_elsewhere"

// MarkReaderFeedEditConflict records that the server changed a feed while an
// edit of it was unsent. The server's values become the edit's base, so that
// discarding shows them and a further server change is noticed again.
func (db *DB) MarkReaderFeedEditConflict(id int64, baseTitle, baseCategory string) error {
	db.WaitForReady()
	_, err := db.Exec(`UPDATE reader_operation_queue
		SET state = ?, last_error = ?, base_title = ?, base_category = ?, updated_at = ? WHERE id = ?`,
		string(ReaderOperationFailed), ReaderEditChangedElsewhere, baseTitle, baseCategory, time.Now().Unix(), id)
	return err
}

// RetryReaderFeedEdit makes a failed edit pending again.
func (db *DB) RetryReaderFeedEdit(provider string, feedID int64) error {
	db.WaitForReady()
	res, err := db.Exec(`UPDATE reader_operation_queue SET state = ?, last_error = '', updated_at = ?
		WHERE provider = ? AND feed_id = ? AND operation = ?`,
		string(ReaderOperationPending), time.Now().Unix(), provider, feedID, feedEditOperation)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// DeleteReaderFeedEdit forgets an edit: it was applied, or abandoned.
func (db *DB) DeleteReaderFeedEdit(id int64) error {
	db.WaitForReady()
	_, err := db.Exec(`DELETE FROM reader_operation_queue WHERE id = ?`, id)
	return err
}

// DeleteReaderFeedEditsForFeed forgets every queued change and the remote
// state of a feed, for example when the feed itself is removed.
func (db *DB) DeleteReaderFeedEditsForFeed(feedID int64) error {
	db.WaitForReady()
	if _, err := db.Exec(`DELETE FROM reader_operation_queue WHERE feed_id = ?`, feedID); err != nil {
		return err
	}
	_, err := db.Exec(`DELETE FROM reader_feed_remote_state WHERE feed_id = ?`, feedID)
	return err
}

// RenameReaderEditCategory points queued edits at a server category's new
// name; an empty name is the default category (the category was deleted).
func (db *DB) RenameReaderEditCategory(provider, from, to string) error {
	db.WaitForReady()
	if _, err := db.Exec(`UPDATE reader_operation_queue SET category = ? WHERE provider = ? AND set_category = 1 AND category = ?`, to, provider, from); err != nil {
		return fmt.Errorf("rename category of queued edits: %w", err)
	}
	if _, err := db.Exec(`UPDATE reader_operation_queue SET base_category = ? WHERE provider = ? AND base_category = ?`, to, provider, from); err != nil {
		return fmt.Errorf("rename base category of queued edits: %w", err)
	}
	return nil
}
