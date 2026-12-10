package freshrss

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/url"
	"strings"
	"time"

	"MrRSS/internal/database"
)

// ErrAlreadySubscribed reports a subscription the account already has.
var ErrAlreadySubscribed = errors.New("the account is already subscribed to this feed")

// ErrNotConfirmed reports a write whose outcome could not be read back from
// the server; nothing is recorded locally.
var ErrNotConfirmed = errors.New("the server did not confirm the subscription")

// RemoteSubscriptionRequest describes a subscription to create on the server.
type RemoteSubscriptionRequest struct {
	URL      string
	Title    string
	Category string // server category name; empty for the default category
}

// RemoteSubscriptionResult is what the server reports after the subscription.
type RemoteSubscriptionResult struct {
	RemoteID       string `json:"remote_id"`
	LocalFeedID    int64  `json:"local_feed_id"`
	Title          string `json:"title"`
	URL            string `json:"url"`
	Category       string `json:"category"`
	ArticlesLoaded int    `json:"articles_loaded"`
	Warning        string `json:"warning,omitempty"`
	// Existing* describe the subscription found when ErrAlreadySubscribed.
	ExistingRemoteID    string `json:"existing_remote_id,omitempty"`
	ExistingLocalFeedID int64  `json:"existing_local_feed_id,omitempty"`
}

// How long to keep reading the list after a timed-out subscribe: the server
// may still finish it.
var confirmAttempts = []time.Duration{0, 2 * time.Second, 4 * time.Second}

// sameFeedURL compares feed addresses the way a user would: scheme, host case
// and a trailing slash do not make a different feed.
func sameFeedURL(a, b string) bool {
	norm := func(raw string) string {
		u, err := url.Parse(strings.TrimSpace(raw))
		if err != nil || u.Host == "" {
			return strings.TrimRight(strings.TrimSpace(raw), "/")
		}
		return strings.ToLower(u.Host) + strings.TrimRight(u.EscapedPath(), "/") + "?" + u.RawQuery
	}
	return norm(a) == norm(b)
}

func findSubscription(subs []Subscription, feedURL string) *Subscription {
	for i := range subs {
		if sameFeedURL(subs[i].URL, feedURL) {
			return &subs[i]
		}
	}
	return nil
}

// newSubscription finds the subscription just created: a new ID with the
// requested URL, or else the only new ID (the server may store the address it
// discovered or was redirected to). Several unmatched new IDs mean another
// client changed the account at the same time, and none is assumed.
func newSubscription(after []Subscription, known map[string]bool, feedURL string) *Subscription {
	var fresh []*Subscription
	for i := range after {
		if known[after[i].ID] {
			continue
		}
		if sameFeedURL(after[i].URL, feedURL) {
			return &after[i]
		}
		fresh = append(fresh, &after[i])
	}
	if len(fresh) == 1 {
		return fresh[0]
	}
	return nil
}

func subscriptionCategory(sub Subscription) string {
	for _, cat := range sub.Categories {
		if name := folderName(cat.ID); name != "" {
			return name
		}
	}
	return ""
}

// AddRemoteSubscription subscribes on the server, reads the result back and
// records the subscription locally with the server's ID. It reports success
// only for a subscription the server lists.
func (s *BidirectionalSyncService) AddRemoteSubscription(ctx context.Context, req RemoteSubscriptionRequest) (*RemoteSubscriptionResult, error) {
	req.URL = strings.TrimSpace(req.URL)
	req.Title = strings.TrimSpace(req.Title)
	req.Category = strings.Trim(strings.TrimSpace(req.Category), "/")
	if req.URL == "" {
		return nil, fmt.Errorf("a feed URL is required")
	}
	if err := s.client.Login(ctx); err != nil {
		return nil, fmt.Errorf("%w: %w", errSyncLogin, err)
	}
	before, err := s.client.GetSubscriptions(ctx)
	if err != nil {
		return nil, fmt.Errorf("read subscriptions: %w", err)
	}
	if existing := findSubscription(before, req.URL); existing != nil {
		result := &RemoteSubscriptionResult{ExistingRemoteID: existing.ID, Title: existing.Title, URL: existing.URL, Category: subscriptionCategory(*existing)}
		var localID int64
		if err := s.db.QueryRow("SELECT id FROM feeds WHERE is_freshrss_source = 1 AND sync_provider = ? AND freshrss_stream_id = ?", s.provider, existing.ID).Scan(&localID); err == nil {
			result.ExistingLocalFeedID = localID
		}
		return result, ErrAlreadySubscribed
	}
	foldersBefore, err := s.client.ListFolders(ctx)
	if err != nil {
		return nil, fmt.Errorf("read categories: %w", err)
	}
	categoryExisted := req.Category == ""
	for _, folder := range foldersBefore {
		if folder.Name == req.Category {
			categoryExisted = true
		}
	}
	known := make(map[string]bool, len(before))
	for _, sub := range before {
		known[sub.ID] = true
	}

	subscribeErr := s.client.SubscribeToFeed(ctx, req.URL, req.Title, req.Category)

	// Read the result back, whatever the reply was: "OK" can mean nothing
	// happened, and a timed-out request may still have succeeded.
	var after []Subscription
	var added *Subscription
	listed := false
	for _, wait := range confirmAttempts {
		if wait > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(wait):
			}
		}
		after, err = s.client.GetSubscriptions(ctx)
		if err != nil {
			continue
		}
		listed = true
		added = newSubscription(after, known, req.URL)
		if added != nil || subscribeErr == nil || errors.Is(subscribeErr, ErrServerRejected) {
			break
		}
	}
	if added == nil {
		// Only with a fresh list: a category whose contents are unknown is
		// never deleted.
		if !categoryExisted && listed && err == nil {
			s.removeFolderIfEmpty(ctx, req.Category, after)
		}
		switch {
		case err != nil:
			return nil, fmt.Errorf("%w: %w", ErrNotConfirmed, err)
		case subscribeErr != nil:
			return nil, subscribeErr
		default:
			return nil, ErrNotConfirmed
		}
	}

	result := &RemoteSubscriptionResult{RemoteID: added.ID, Title: added.Title, URL: added.URL, Category: subscriptionCategory(*added)}
	if req.Category != "" && result.Category != req.Category {
		result.Warning = fmt.Sprintf("the server placed the subscription in %q", result.Category)
	}
	if _, err := s.createFeedsFromSubscriptions(ctx, after); err != nil {
		return result, fmt.Errorf("the server added the subscription, but saving it locally failed: %w", err)
	}
	if err := s.db.QueryRow("SELECT id FROM feeds WHERE is_freshrss_source = 1 AND sync_provider = ? AND freshrss_stream_id = ?", s.provider, added.ID).Scan(&result.LocalFeedID); err != nil {
		return result, fmt.Errorf("the server added the subscription, but it was not found locally: %w", err)
	}
	// The server may need a moment to fetch new articles; a later sync
	// brings in anything missed here.
	articlesCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if page, err := s.client.GetStreamContents(articlesCtx, added.ID, nil, 100, ""); err == nil {
		saved, saveErr := s.saveArticlesFromServer(articlesCtx, page.Items)
		result.ArticlesLoaded = saved
		if saveErr != nil {
			log.Printf("[Reader] Saving first articles of %s: %v", added.ID, saveErr)
		}
	} else {
		log.Printf("[Reader] Loading first articles of %s: %v", added.ID, err)
	}
	return result, nil
}

// removeFolderIfEmpty undoes a category the server created while rejecting a
// subscription. Categories that hold anything are left alone.
func (s *BidirectionalSyncService) removeFolderIfEmpty(ctx context.Context, name string, subs []Subscription) {
	if name == "" {
		return
	}
	for _, sub := range subs {
		if subscriptionCategory(sub) == name {
			return
		}
	}
	folders, err := s.client.ListFolders(ctx)
	if err != nil {
		return
	}
	for _, folder := range folders {
		if folder.Name == name {
			if err := s.client.DeleteFolder(ctx, name); err != nil {
				log.Printf("[Reader] Removing empty category left by a failed subscription: %v", err)
			}
			return
		}
	}
}

// ListRemoteFolders logs in and returns the server's categories.
func (s *BidirectionalSyncService) ListRemoteFolders(ctx context.Context) ([]Folder, error) {
	if err := s.client.Login(ctx); err != nil {
		return nil, fmt.Errorf("%w: %w", errSyncLogin, err)
	}
	return s.client.ListFolders(ctx)
}

// ErrLoginFailed reports credentials the server refused; an unreachable
// server is not a login failure.
func ErrLoginFailed(err error) bool { return errors.Is(err, ErrBadCredentials) }

// NewServiceForAccount builds a service for an enabled, configured account.
func NewServiceForAccount(db *database.DB, provider string) (*BidirectionalSyncService, error) {
	if !database.ValidReaderProvider(provider) {
		return nil, fmt.Errorf("unknown account %q", provider)
	}
	if enabled, err := db.GetSetting(provider + "_enabled"); err != nil || enabled != "true" {
		return nil, fmt.Errorf("the %s account is not enabled", provider)
	}
	serverURL, username, password, err := db.GetReaderConfig(provider)
	if err != nil || serverURL == "" || username == "" || password == "" {
		return nil, fmt.Errorf("the %s account settings are incomplete", provider)
	}
	return NewBidirectionalSyncServiceForProvider(serverURL, username, password, provider, db), nil
}
