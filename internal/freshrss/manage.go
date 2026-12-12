package freshrss

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"

	"MrRSS/internal/database"
	"MrRSS/internal/models"
)

// ManageError is a subscription or category change that was refused, failed
// or could not be confirmed. Reason is stable and shown by the interface:
//
//	not_synced, mixed_category, out_of_sync, not_found, default_category,
//	category_exists, invalid_name: refused before contacting the server
//	rejected, not_applied: the server refused or ignored the change
//	unreachable, timeout, login_failed: the server could not be asked
type ManageError struct {
	Reason string
	Err    error
}

func (e *ManageError) Error() string {
	if e.Err == nil {
		return e.Reason
	}
	return e.Reason + ": " + e.Err.Error()
}

func (e *ManageError) Unwrap() error { return e.Err }

func refuse(reason, message string) error {
	return &ManageError{Reason: reason, Err: errors.New(message)}
}

// serverFailure names a failed request to the server.
func serverFailure(err error) error {
	reason := "unreachable"
	switch {
	case errors.Is(err, ErrBadCredentials):
		reason = "login_failed"
	case errors.Is(err, context.DeadlineExceeded):
		reason = "timeout"
	case errors.Is(err, ErrServerRejected):
		reason = "rejected"
	}
	return &ManageError{Reason: reason, Err: err}
}

// syncedFeed returns a feed of this account that the server knows.
func (s *BidirectionalSyncService) syncedFeed(feedID int64) (*models.Feed, error) {
	feed, err := s.db.GetFeedByID(feedID)
	if err != nil {
		return nil, refuse("not_synced", "feed not found")
	}
	if !feed.IsFreshRSSSource || feed.SyncProvider != s.provider || feed.FreshRSSStreamID == "" {
		return nil, refuse("not_synced", "the feed is not synced with this account")
	}
	return feed, nil
}

// subscriptionGone reads the server twice: a feed missing from the
// subscription list may only be hidden, so it must be missing from the OPML
// export too. Any failed request is an error, never a "gone".
func (s *BidirectionalSyncService) subscriptionGone(ctx context.Context, feed *models.Feed) (bool, error) {
	subs, err := s.client.GetSubscriptions(ctx)
	if err != nil {
		return false, err
	}
	if findByID(subs, feed.FreshRSSStreamID) != nil || findSubscription(subs, feed.URL) != nil {
		return false, nil
	}
	exported, err := s.client.ExportedFeedURLs(ctx)
	if err != nil {
		return false, err
	}
	for _, u := range exported {
		if sameFeedURL(u, feed.URL) {
			return false, nil
		}
	}
	return true, nil
}

// UnsubscribeFeed unsubscribes on the server, confirms the subscription is
// gone, and then deletes the local copy with its articles. Nothing is queued:
// when the server cannot be asked or does not confirm, nothing local changes.
func (s *BidirectionalSyncService) UnsubscribeFeed(ctx context.Context, feedID int64) error {
	feed, err := s.syncedFeed(feedID)
	if err != nil {
		return err
	}
	if err := s.client.Login(ctx); err != nil {
		return serverFailure(err)
	}
	sendErr := s.client.Unsubscribe(ctx, feed.FreshRSSStreamID)
	if sendErr != nil && !errors.Is(sendErr, ErrServerRejected) {
		return serverFailure(sendErr)
	}
	// A refusal can mean it was already unsubscribed elsewhere: read back.
	gone, err := s.subscriptionGone(ctx, feed)
	if err != nil {
		return serverFailure(err)
	}
	if !gone {
		if sendErr != nil {
			return serverFailure(sendErr)
		}
		return &ManageError{Reason: "not_applied", Err: errors.New("the subscription is still on the server")}
	}
	log.Printf("[Reader] Unsubscribed %s on the server; removing the local copy", feed.FreshRSSStreamID)
	return s.db.DeleteFeed(feed.ID)
}

// reconcileRemoteStates marks synced feeds missing from the subscription
// list: hidden when the OPML export still has them, removed when it does not.
// Nothing is deleted; a feed that comes back is unmarked.
func (s *BidirectionalSyncService) reconcileRemoteStates(ctx context.Context, subs []Subscription) error {
	feeds, err := s.db.GetFeeds()
	if err != nil {
		return err
	}
	states, err := s.db.ReaderFeedRemoteStates(s.provider)
	if err != nil {
		return err
	}
	var missing []models.Feed
	for _, feed := range feeds {
		if !feed.IsFreshRSSSource || feed.SyncProvider != s.provider {
			continue
		}
		listed := (feed.FreshRSSStreamID != "" && findByID(subs, feed.FreshRSSStreamID) != nil) || findSubscription(subs, feed.URL) != nil
		if !listed {
			missing = append(missing, feed)
			continue
		}
		if states[feed.ID] != "" {
			if err := s.db.SetReaderFeedRemoteState(s.provider, feed.ID, ""); err != nil {
				return err
			}
		}
	}
	if len(missing) == 0 {
		return nil
	}
	if len(subs) == 0 {
		// An empty list is more likely a server problem than an account
		// emptied on purpose; decide on the next complete answer.
		log.Printf("[Sync] The server listed no subscriptions; not marking %d feeds", len(missing))
		return nil
	}
	exported, err := s.client.ExportedFeedURLs(ctx)
	if err != nil {
		return fmt.Errorf("read the OPML export: %w", err)
	}
	for _, feed := range missing {
		state := database.ReaderFeedRemoved
		for _, u := range exported {
			if sameFeedURL(u, feed.URL) {
				state = database.ReaderFeedHidden
				break
			}
		}
		if states[feed.ID] == state {
			continue
		}
		log.Printf("[Sync] Feed %d (%s) is %s on the server; its articles stay here", feed.ID, feed.FreshRSSStreamID, state)
		if err := s.db.SetReaderFeedRemoteState(s.provider, feed.ID, state); err != nil {
			return err
		}
		if state == database.ReaderFeedRemoved {
			// An edit of a subscription that no longer exists can never be sent.
			if edit, err := s.db.GetReaderFeedEdit(s.provider, feed.ID); err == nil {
				log.Printf("[Sync] Dropping the unsent edit of feed %d", feed.ID)
				if err := s.db.DeleteReaderFeedEdit(edit.ID); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// CategoryOutcome reports a category change confirmed by the server.
type CategoryOutcome struct {
	// Category is the category's new local name; empty after a deletion.
	Category string `json:"category"`
	// Moved counts subscriptions moved to the default category by a deletion.
	Moved int `json:"moved"`
	// DefaultCategory is the server's name of the default category the
	// subscriptions moved to ("未分类" on a Chinese account).
	DefaultCategory string `json:"default_category,omitempty"`
}

// serverCategoryOf finds the server category shown locally as localName: the
// one its feeds are in on the server. The local name can differ (a suffix is
// added when a local category has the same name).
func (s *BidirectionalSyncService) serverCategoryOf(localName string, subs []Subscription) (string, error) {
	feeds, err := s.db.GetFeeds()
	if err != nil {
		return "", err
	}
	edits, err := s.db.ListReaderFeedEdits(s.provider, "")
	if err != nil {
		return "", err
	}
	// A feed moved here in MrRSS but not yet on the server says nothing
	// about the server category.
	moving := map[int64]bool{}
	for _, edit := range edits {
		moving[edit.FeedID] = edit.SetCategory
	}
	names := map[string]bool{}
	found := false
	for _, feed := range feeds {
		if feed.Category != localName {
			continue
		}
		found = true
		if !feed.IsFreshRSSSource || feed.SyncProvider != s.provider {
			return "", refuse("mixed_category", "the category holds feeds of another account")
		}
		if moving[feed.ID] {
			continue
		}
		if sub := findByID(subs, feed.FreshRSSStreamID); sub != nil {
			names[subscriptionCategory(*sub)] = true
		}
	}
	if !found {
		return "", refuse("not_found", "no feeds of this account are in the category")
	}
	if len(names) != 1 {
		return "", refuse("out_of_sync", "the category's feeds are in different server categories; sync first")
	}
	for name := range names {
		if name == "" {
			return "", refuse("not_found", "the feeds are in no server category")
		}
		return name, nil
	}
	return "", nil
}

// prepareCategoryChange logs in and finds the server category behind a local one.
func (s *BidirectionalSyncService) prepareCategoryChange(ctx context.Context, localName string) (string, []Subscription, error) {
	if err := s.client.Login(ctx); err != nil {
		return "", nil, serverFailure(err)
	}
	subs, err := s.client.GetSubscriptions(ctx)
	if err != nil {
		return "", nil, serverFailure(err)
	}
	name, err := s.serverCategoryOf(localName, subs)
	if err != nil {
		return "", nil, err
	}
	if isDefaultCategory(name) {
		return "", nil, refuse("default_category", "the default category cannot be changed")
	}
	return name, subs, nil
}

// finishCategoryChange brings local feeds in line with the server after a
// confirmed change and returns the local name of the server category.
func (s *BidirectionalSyncService) finishCategoryChange(ctx context.Context, after []Subscription, from, to string) string {
	if err := s.db.RenameReaderEditCategory(s.provider, from, to); err != nil {
		log.Printf("[Reader] Updating queued edits after a category change: %v", err)
	}
	if _, err := s.createFeedsFromSubscriptions(ctx, after); err != nil {
		log.Printf("[Reader] Refreshing subscriptions after a category change: %v", err)
	}
	if to == "" {
		return ""
	}
	feeds, err := s.db.GetFeeds()
	if err != nil {
		return to
	}
	for _, sub := range after {
		if subscriptionCategory(sub) != to {
			continue
		}
		for _, feed := range feeds {
			if feed.IsFreshRSSSource && feed.SyncProvider == s.provider && feed.FreshRSSStreamID == sub.ID {
				return feed.Category
			}
		}
	}
	return to
}

func validCategoryName(name string) bool {
	return name != "" && len(name) <= 255 && !strings.ContainsAny(name, "\r\n\t")
}

// RenameCategory renames a server category, confirmed from the category and
// subscription lists. Merging into an existing category is refused: FreshRSS
// ignores such a rename.
func (s *BidirectionalSyncService) RenameCategory(ctx context.Context, localName, newName string) (CategoryOutcome, error) {
	newName = strings.TrimSpace(newName)
	if !validCategoryName(newName) {
		return CategoryOutcome{}, refuse("invalid_name", "a category name is required")
	}
	from, subs, err := s.prepareCategoryChange(ctx, localName)
	if err != nil {
		return CategoryOutcome{}, err
	}
	if newName == from {
		return CategoryOutcome{Category: localName}, nil
	}
	folders, err := s.client.ListFolders(ctx)
	if err != nil {
		return CategoryOutcome{}, serverFailure(err)
	}
	taken := isDefaultCategory(newName)
	for _, folder := range folders {
		if folder.Name != from && strings.EqualFold(folder.Name, newName) {
			taken = true
		}
	}
	if taken {
		return CategoryOutcome{}, refuse("category_exists", "a category with this name already exists")
	}
	if err := s.client.RenameFolder(ctx, from, newName); err != nil {
		return CategoryOutcome{}, serverFailure(err)
	}
	after, err := s.client.GetSubscriptions(ctx)
	if err != nil {
		return CategoryOutcome{}, serverFailure(err)
	}
	for _, before := range subs {
		if subscriptionCategory(before) != from {
			continue
		}
		if moved := findByID(after, before.ID); moved != nil && subscriptionCategory(*moved) != newName {
			return CategoryOutcome{}, &ManageError{Reason: "not_applied", Err: errors.New("the server did not rename the category")}
		}
	}
	log.Printf("[Reader] Renamed category on the server")
	return CategoryOutcome{Category: s.finishCategoryChange(ctx, after, from, newName)}, nil
}

// DeleteCategory deletes a server category. FreshRSS moves its subscriptions
// to the default category; they keep their articles.
func (s *BidirectionalSyncService) DeleteCategory(ctx context.Context, localName string) (CategoryOutcome, error) {
	name, subs, err := s.prepareCategoryChange(ctx, localName)
	if err != nil {
		return CategoryOutcome{}, err
	}
	if err := s.client.DeleteFolder(ctx, name); err != nil {
		return CategoryOutcome{}, serverFailure(err)
	}
	folders, err := s.client.ListFolders(ctx)
	if err != nil {
		return CategoryOutcome{}, serverFailure(err)
	}
	for _, folder := range folders {
		if folder.Name == name {
			return CategoryOutcome{}, &ManageError{Reason: "not_applied", Err: errors.New("the category is still on the server")}
		}
	}
	after, err := s.client.GetSubscriptions(ctx)
	if err != nil {
		return CategoryOutcome{}, serverFailure(err)
	}
	moved, defaultName := 0, ""
	for _, before := range subs {
		if subscriptionCategory(before) != name {
			continue
		}
		if sub := findByID(after, before.ID); sub != nil {
			moved++
			defaultName = subscriptionCategory(*sub)
		}
	}
	log.Printf("[Reader] Deleted a category on the server; %d subscriptions moved to the default category", moved)
	s.finishCategoryChange(ctx, after, name, "")
	return CategoryOutcome{Moved: moved, DefaultCategory: defaultName}, nil
}
