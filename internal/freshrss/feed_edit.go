package freshrss

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"strings"

	"MrRSS/internal/database"
	"MrRSS/internal/models"
)

// FeedSyncState is what the interface shows for a synced feed.
type FeedSyncState string

const (
	FeedSynced  FeedSyncState = "synced"
	FeedPending FeedSyncState = "pending"
	FeedFailed  FeedSyncState = "failed"
)

// ErrNotSyncedFeed reports an edit of a feed that does not belong to the account.
var ErrNotSyncedFeed = errors.New("the feed is not synced with this account")

// FeedEditOutcome reports what happened to an edit.
type FeedEditOutcome struct {
	State FeedSyncState `json:"sync_state"`
	// Reason explains a pending or failed edit: rejected, not_applied,
	// not_found, unreachable, timeout, login_failed.
	Reason string `json:"reason,omitempty"`
}

// FeedEditRequest changes a synced feed's title and/or category; nil leaves
// a field as it is. Category is the local category name.
type FeedEditRequest struct {
	Title    *string
	Category *string
}

// EditFeed records an edit of a synced feed, shows it locally at once and
// tries to apply it on the server. A failed attempt keeps the edit queued:
// pending ones are retried by every sync, failed ones wait for the user.
func (s *BidirectionalSyncService) EditFeed(ctx context.Context, feedID int64, req FeedEditRequest) (FeedEditOutcome, error) {
	feed, edit, err := s.prepareFeedEdit(feedID, req)
	if err != nil {
		return FeedEditOutcome{}, err
	}
	if edit == nil {
		return s.feedState(feed.ID), nil
	}
	saved, err := s.db.SaveReaderFeedEdit(*edit)
	if err != nil {
		return FeedEditOutcome{}, err
	}
	if err := s.showEditLocally(feed, saved); err != nil {
		return FeedEditOutcome{}, err
	}
	if err := s.client.Login(ctx); err != nil {
		return s.recordAttempt(saved, fmt.Errorf("%w: %w", errSyncLogin, err)), nil
	}
	return s.pushFeedEdit(ctx, saved, nil), nil
}

// prepareFeedEdit validates an edit; a nil edit means nothing changes.
func (s *BidirectionalSyncService) prepareFeedEdit(feedID int64, req FeedEditRequest) (*models.Feed, *database.ReaderFeedEdit, error) {
	feed, err := s.db.GetFeedByID(feedID)
	if err != nil {
		return nil, nil, err
	}
	if !feed.IsFreshRSSSource || feed.SyncProvider != s.provider || feed.FreshRSSStreamID == "" {
		return nil, nil, ErrNotSyncedFeed
	}
	edit := database.ReaderFeedEdit{
		Provider: s.provider, FeedID: feed.ID, RemoteID: feed.FreshRSSStreamID,
		BaseTitle: feed.Title, BaseCategory: remoteCategoryName(feed.Category),
	}
	if req.Title != nil {
		title := strings.TrimSpace(*req.Title)
		if title == "" {
			return nil, nil, fmt.Errorf("a title is required")
		}
		if title != feed.Title {
			edit.SetTitle, edit.Title = true, title
		}
	}
	if req.Category != nil {
		target := remoteCategoryName(strings.Trim(strings.TrimSpace(*req.Category), "/"))
		if target != remoteCategoryName(feed.Category) {
			edit.SetCategory, edit.Category = true, target
		}
	}
	if !edit.SetTitle && !edit.SetCategory {
		return feed, nil, nil
	}
	return feed, &edit, nil
}

// showEditLocally applies the edit's targets to the local feed.
func (s *BidirectionalSyncService) showEditLocally(feed *models.Feed, edit database.ReaderFeedEdit) error {
	title, category := feed.Title, feed.Category
	if edit.SetTitle {
		title = edit.Title
	}
	if edit.SetCategory {
		feeds, err := s.db.GetFeeds()
		if err != nil {
			return err
		}
		byCategory := map[string][]*models.Feed{}
		for i := range feeds {
			if feeds[i].ID != feed.ID {
				byCategory[feeds[i].Category] = append(byCategory[feeds[i].Category], &feeds[i])
			}
		}
		category = s.localCategoryName(edit.Category, byCategory)
		if edit.Category == "" {
			category = ""
		}
	}
	_, err := s.db.Exec("UPDATE feeds SET title = ?, category = ? WHERE id = ?", title, category, feed.ID)
	return err
}

func (s *BidirectionalSyncService) feedState(feedID int64) FeedEditOutcome {
	edit, err := s.db.GetReaderFeedEdit(s.provider, feedID)
	if err != nil {
		return FeedEditOutcome{State: FeedSynced}
	}
	return FeedEditOutcome{State: FeedSyncState(edit.State), Reason: edit.LastError}
}

// recordAttempt keeps an edit that could not be applied: network trouble
// leaves it pending, a refusal marks it failed.
func (s *BidirectionalSyncService) recordAttempt(edit database.ReaderFeedEdit, err error) FeedEditOutcome {
	reason, state := "unreachable", database.ReaderOperationPending
	switch {
	case errors.Is(err, ErrServerRejected):
		reason, state = "rejected", database.ReaderOperationFailed
	case errors.Is(err, errEditNotApplied):
		reason, state = "not_applied", database.ReaderOperationFailed
	case errors.Is(err, errEditTargetGone):
		reason, state = "not_found", database.ReaderOperationFailed
	case errors.Is(err, ErrBadCredentials):
		reason = "login_failed"
	case errors.Is(err, context.DeadlineExceeded):
		reason = "timeout"
	}
	log.Printf("[Reader] Edit of feed %d not applied (%s): %v", edit.FeedID, reason, err)
	if markErr := s.db.MarkReaderFeedEdit(edit.ID, state, reason); markErr != nil {
		log.Printf("[Reader] Recording the edit attempt: %v", markErr)
	}
	return FeedEditOutcome{State: FeedSyncState(state), Reason: reason}
}

var (
	errEditNotApplied = errors.New("the server did not apply the edit")
	errEditTargetGone = errors.New("the subscription is no longer on the server")
)

// pushFeedEdit sends one edit and confirms it from the subscription list.
// The client must be logged in.
func (s *BidirectionalSyncService) pushFeedEdit(ctx context.Context, edit database.ReaderFeedEdit, _ []Subscription) FeedEditOutcome {
	before, err := s.client.GetSubscriptions(ctx)
	if err != nil {
		return s.recordAttempt(edit, err)
	}
	current := findByID(before, edit.RemoteID)
	if current == nil {
		return s.recordAttempt(edit, errEditTargetGone)
	}
	request := SubscriptionEdit{StreamID: edit.RemoteID, From: subscriptionCategory(*current)}
	if edit.SetTitle && current.Title != edit.Title {
		request.Title = edit.Title
	}
	if edit.SetCategory && !sameCategory(subscriptionCategory(*current), edit.Category) {
		request.Move, request.MoveTo = true, edit.Category
	}
	if request.Title != "" || request.Move {
		if err := s.client.EditSubscription(ctx, request); err != nil {
			return s.recordAttempt(edit, err)
		}
	}
	// "OK" does not prove anything changed: read it back.
	after, err := s.client.GetSubscriptions(ctx)
	if err != nil {
		return s.recordAttempt(edit, err)
	}
	updated := findByID(after, edit.RemoteID)
	if updated == nil {
		return s.recordAttempt(edit, errEditTargetGone)
	}
	if !editApplied(edit, *updated) {
		return s.recordAttempt(edit, errEditNotApplied)
	}
	if err := s.db.DeleteReaderFeedEdit(edit.ID); err != nil {
		log.Printf("[Reader] Clearing an applied edit: %v", err)
	}
	// Bring the local copy in line with the server, including category names.
	if _, err := s.createFeedsFromSubscriptions(ctx, after); err != nil {
		log.Printf("[Reader] Refreshing subscriptions after an edit: %v", err)
	}
	return FeedEditOutcome{State: FeedSynced}
}

func editApplied(edit database.ReaderFeedEdit, sub Subscription) bool {
	return (!edit.SetTitle || sub.Title == edit.Title) &&
		(!edit.SetCategory || sameCategory(subscriptionCategory(sub), edit.Category))
}

// sameCategory treats the server's default category (named in the
// account's language, "未分类" in Chinese) as the empty name.
func sameCategory(server, target string) bool {
	if target == "" || isDefaultCategory(target) {
		return server == "" || isDefaultCategory(server)
	}
	return server == target
}

func findByID(subs []Subscription, id string) *Subscription {
	for i := range subs {
		if subs[i].ID == id {
			return &subs[i]
		}
	}
	return nil
}

// pushPendingFeedEdits sends every pending edit; used by sync after login.
func (s *BidirectionalSyncService) pushPendingFeedEdits(ctx context.Context) (int, error) {
	edits, err := s.db.ListReaderFeedEdits(s.provider, database.ReaderOperationPending)
	if err != nil {
		return 0, err
	}
	applied := 0
	for _, edit := range edits {
		if err := ctx.Err(); err != nil {
			return applied, err
		}
		if s.pushFeedEdit(ctx, edit, nil).State == FeedSynced {
			applied++
		}
	}
	return applied, nil
}

// RetryFeedEdit sends a failed or pending edit again now.
func (s *BidirectionalSyncService) RetryFeedEdit(ctx context.Context, feedID int64) (FeedEditOutcome, error) {
	if err := s.db.RetryReaderFeedEdit(s.provider, feedID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return FeedEditOutcome{State: FeedSynced}, nil
		}
		return FeedEditOutcome{}, err
	}
	edit, err := s.db.GetReaderFeedEdit(s.provider, feedID)
	if err != nil {
		return FeedEditOutcome{}, err
	}
	if err := s.client.Login(ctx); err != nil {
		return s.recordAttempt(edit, fmt.Errorf("%w: %w", errSyncLogin, err)), nil
	}
	return s.pushFeedEdit(ctx, edit, nil), nil
}

// DiscardFeedEdit abandons an unsent edit and shows the server's values
// again, as last known.
func (s *BidirectionalSyncService) DiscardFeedEdit(feedID int64) error {
	edit, err := s.db.GetReaderFeedEdit(s.provider, feedID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	feed, err := s.db.GetFeedByID(feedID)
	if err != nil {
		return err
	}
	restore := database.ReaderFeedEdit{SetTitle: edit.SetTitle, Title: edit.BaseTitle, SetCategory: edit.SetCategory, Category: edit.BaseCategory}
	if err := s.showEditLocally(feed, restore); err != nil {
		return err
	}
	return s.db.DeleteReaderFeedEdit(edit.ID)
}

// editReconciliation is what a pull does with an unsent edit.
type editReconciliation int

const (
	editOpen       editReconciliation = iota // still to be sent
	editSettled                              // the server has the edit's values
	editOverridden                           // the server was changed elsewhere meanwhile
)

// reconcileEdit decides, during a pull, what to do with an unsent edit of a
// synced feed and which local values to keep instead of the server's. A
// change made on the server meanwhile is a conflict: the server's values are
// shown and the edit waits for the user (retry applies it, discard drops it).
func reconcileEdit(edit database.ReaderFeedEdit, serverTitle, serverCategory string) (keepTitle, keepCategory bool, result editReconciliation) {
	titleDiffers := edit.SetTitle && serverTitle != edit.Title
	categoryDiffers := edit.SetCategory && !sameCategory(serverCategory, edit.Category)
	if !titleDiffers && !categoryDiffers {
		return false, false, editSettled
	}
	changed := (edit.SetTitle && serverTitle != edit.BaseTitle) ||
		(edit.SetCategory && !sameCategory(serverCategory, edit.BaseCategory))
	if changed {
		return false, false, editOverridden
	}
	if edit.LastError == database.ReaderEditChangedElsewhere {
		// An unresolved conflict keeps showing the server's values.
		return false, false, editOpen
	}
	return titleDiffers, categoryDiffers, editOpen
}

// QueueFeedEdit records an edit and shows it locally without sending it; a
// running sync sends it in its push stage.
func (s *BidirectionalSyncService) QueueFeedEdit(feedID int64, req FeedEditRequest) (FeedEditOutcome, error) {
	feed, edit, err := s.prepareFeedEdit(feedID, req)
	if err != nil || edit == nil {
		if err == nil {
			return s.feedState(feedID), nil
		}
		return FeedEditOutcome{}, err
	}
	saved, err := s.db.SaveReaderFeedEdit(*edit)
	if err != nil {
		return FeedEditOutcome{}, err
	}
	if err := s.showEditLocally(feed, saved); err != nil {
		return FeedEditOutcome{}, err
	}
	return FeedEditOutcome{State: FeedPending}, nil
}
