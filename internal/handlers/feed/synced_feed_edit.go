package feed

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"MrRSS/internal/freshrss"
	"MrRSS/internal/handlers/core"
	"MrRSS/internal/handlers/response"
	"MrRSS/internal/models"
	"MrRSS/internal/utils/redact"
	"MrRSS/internal/utils/urlutil"
)

// syncedFeedUpdate is what an edit of a synced (reader account) feed may
// change: its title and category on the server, and display settings that
// stay on this device.
type syncedFeedUpdate struct {
	Title             string
	URL               string
	Category          string
	HideFromTimeline  bool
	IsImageMode       bool
	ArticleViewMode   string
	AutoExpandContent string
	Tags              []int64
}

type syncedFeedFailure struct {
	Success bool   `json:"success"`
	Reason  string `json:"reason"`
	Message string `json:"message"`
}

func failSynced(w http.ResponseWriter, status int, reason, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(syncedFeedFailure{Reason: reason, Message: message})
}

// Providers whose subscription edits were verified against the server.
var editableProviders = map[string]bool{"freshrss": true}

// sameAddress compares addresses as the interface shows them: the feed list
// masks access keys, so an unchanged address comes back masked.
func sameAddress(a, b string) bool {
	norm := func(u string) string { return redact.String(strings.TrimRight(urlutil.NormalizeFeedURL(u), "/")) }
	return norm(a) == norm(b)
}

// readerEditor returns a service for the feed's account and whether it may
// send now; with a sync running, the edit is only queued and that sync's
// push stage sends it.
func readerEditor(h *core.Handler, provider string) (*freshrss.BidirectionalSyncService, func(), error) {
	service, err := freshrss.NewServiceForAccount(h.DB, provider)
	if err != nil {
		return nil, nil, err
	}
	release, acquired := freshrss.AcquireSync(h.DB, provider)
	if !acquired {
		return service, nil, nil
	}
	return service, release, nil
}

// applySyncedEdit queues an edit of a synced feed and sends it at once when
// no sync is running.
func applySyncedEdit(ctx context.Context, h *core.Handler, feed *models.Feed, req freshrss.FeedEditRequest) (freshrss.FeedEditOutcome, error) {
	service, release, err := readerEditor(h, feed.SyncProvider)
	if err != nil {
		return freshrss.FeedEditOutcome{}, err
	}
	if release == nil {
		return service.QueueFeedEdit(feed.ID, req)
	}
	defer release()
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	return service.EditFeed(ctx, feed.ID, req)
}

// updateSyncedFeed handles /feeds/update for a feed of a reader account.
func updateSyncedFeed(h *core.Handler, w http.ResponseWriter, r *http.Request, feed *models.Feed, req syncedFeedUpdate) {
	if !editableProviders[feed.SyncProvider] {
		failSynced(w, http.StatusBadRequest, "account_unsupported", "feeds of this account cannot be edited yet")
		return
	}
	if req.URL != "" && !sameAddress(req.URL, feed.URL) {
		failSynced(w, http.StatusConflict, "url_change_unsupported",
			"the reader server cannot change a subscription's address; unsubscribe and add the new address instead")
		return
	}
	// Display settings stay on this device; title and category are left to
	// the reader edit below.
	if err := h.DB.UpdateFeed(feed.ID, feed.Title, feed.URL, feed.Category, feed.ScriptPath, req.HideFromTimeline,
		feed.ProxyURL, feed.ProxyEnabled, feed.RefreshInterval, req.IsImageMode, feed.Type, feed.XPathItem,
		feed.XPathItemTitle, feed.XPathItemContent, feed.XPathItemUri, feed.XPathItemAuthor, feed.XPathItemTimestamp,
		feed.XPathItemTimeFormat, feed.XPathItemThumbnail, feed.XPathItemCategories, feed.XPathItemUid,
		req.ArticleViewMode, req.AutoExpandContent, feed.EmailAddress, feed.EmailIMAPServer, feed.EmailUsername,
		feed.EmailPassword, feed.EmailFolder, feed.EmailIMAPPort); err != nil {
		response.Error(w, err, http.StatusInternalServerError)
		return
	}
	if req.Tags != nil {
		if err := h.DB.SetFeedTags(feed.ID, req.Tags); err != nil {
			response.Error(w, err, http.StatusInternalServerError)
			return
		}
	}
	title, category := req.Title, req.Category
	outcome, err := applySyncedEdit(r.Context(), h, feed, freshrss.FeedEditRequest{Title: &title, Category: &category})
	if err != nil {
		log.Printf("[Reader] Editing feed %d: %v", feed.ID, err)
		failSynced(w, http.StatusBadRequest, "invalid_edit", err.Error())
		return
	}
	response.JSON(w, outcome)
}

// moveSyncedFeed changes the category of a synced feed dragged in the sidebar.
func moveSyncedFeed(ctx context.Context, h *core.Handler, feed *models.Feed, category string) (freshrss.FeedEditOutcome, error) {
	if !editableProviders[feed.SyncProvider] {
		return freshrss.FeedEditOutcome{}, errors.New("feeds of this account cannot be moved yet")
	}
	return applySyncedEdit(ctx, h, feed, freshrss.FeedEditRequest{Category: &category})
}

// HandleRetrySyncedFeedEdit sends a feed's queued edit again.
// @Summary      Retry a feed edit
// @Description  Sends the title or category change of a synced feed to its reader account again and confirms it from the server.
// @Tags         freshrss
// @Produce      json
// @Param        feed_id  query     int64  true  "Local feed ID"
// @Success      200  {object}  freshrss.FeedEditOutcome
// @Failure      400  {object}  syncedFeedFailure
// @Router       /reader/feed-edits/retry [post]
func HandleRetrySyncedFeedEdit(h *core.Handler, w http.ResponseWriter, r *http.Request) {
	feed, ok := syncedFeedFromQuery(h, w, r)
	if !ok {
		return
	}
	service, release, err := readerEditor(h, feed.SyncProvider)
	if err != nil {
		failSynced(w, http.StatusBadRequest, "account_unavailable", err.Error())
		return
	}
	if release == nil {
		failSynced(w, http.StatusConflict, "sync_running", "a sync is running and will send the change")
		return
	}
	defer release()
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	outcome, err := service.RetryFeedEdit(ctx, feed.ID)
	if err != nil {
		response.Error(w, err, http.StatusInternalServerError)
		return
	}
	response.JSON(w, outcome)
}

// HandleDiscardSyncedFeedEdit abandons a feed's queued edit.
// @Summary      Discard a feed edit
// @Description  Abandons an unsent title or category change of a synced feed and shows the server's values again.
// @Tags         freshrss
// @Produce      json
// @Param        feed_id  query     int64  true  "Local feed ID"
// @Success      200  {object}  freshrss.FeedEditOutcome
// @Failure      400  {object}  syncedFeedFailure
// @Router       /reader/feed-edits/discard [post]
func HandleDiscardSyncedFeedEdit(h *core.Handler, w http.ResponseWriter, r *http.Request) {
	feed, ok := syncedFeedFromQuery(h, w, r)
	if !ok {
		return
	}
	service, err := freshrss.NewServiceForAccount(h.DB, feed.SyncProvider)
	if err != nil {
		failSynced(w, http.StatusBadRequest, "account_unavailable", err.Error())
		return
	}
	if err := service.DiscardFeedEdit(feed.ID); err != nil {
		response.Error(w, err, http.StatusInternalServerError)
		return
	}
	response.JSON(w, freshrss.FeedEditOutcome{State: freshrss.FeedSynced})
}

func syncedFeedFromQuery(h *core.Handler, w http.ResponseWriter, r *http.Request) (*models.Feed, bool) {
	if r.Method != http.MethodPost {
		response.Error(w, nil, http.StatusMethodNotAllowed)
		return nil, false
	}
	id, err := strconv.ParseInt(strings.TrimSpace(r.URL.Query().Get("feed_id")), 10, 64)
	if err != nil || id <= 0 {
		failSynced(w, http.StatusBadRequest, "invalid_request", "a feed_id is required")
		return nil, false
	}
	feed, err := h.DB.GetFeedByID(id)
	if err != nil || !feed.IsFreshRSSSource {
		failSynced(w, http.StatusBadRequest, "invalid_request", "not a synced feed")
		return nil, false
	}
	return feed, true
}
