package feed

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"time"

	"MrRSS/internal/freshrss"
	"MrRSS/internal/handlers/core"
	"MrRSS/internal/handlers/response"
)

// manageStatus maps a refused or failed change to an HTTP status.
func manageStatus(reason string) int {
	switch reason {
	case "category_exists":
		return http.StatusConflict
	case "rejected", "not_applied", "unreachable", "timeout", "login_failed":
		return http.StatusBadGateway
	default:
		return http.StatusBadRequest
	}
}

// runManaged runs a subscription or category change of a reader account
// while holding the account's sync lock. Destructive changes are never
// queued: with a sync running the user is asked to try again.
func runManaged(w http.ResponseWriter, r *http.Request, h *core.Handler, provider string, change func(context.Context, *freshrss.BidirectionalSyncService) (any, error)) {
	if !editableProviders[provider] {
		failSynced(w, http.StatusBadRequest, "account_unsupported", "this account cannot be managed yet")
		return
	}
	service, release, err := readerEditor(h, provider)
	if err != nil {
		failSynced(w, http.StatusBadRequest, "account_unavailable", err.Error())
		return
	}
	if release == nil {
		failSynced(w, http.StatusConflict, "sync_running", "a sync is running; try again when it ends")
		return
	}
	defer release()
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	result, err := change(ctx, service)
	if err != nil {
		var manageErr *freshrss.ManageError
		if errors.As(err, &manageErr) {
			log.Printf("[Reader] Change not made (%s)", manageErr.Reason)
			failSynced(w, manageStatus(manageErr.Reason), manageErr.Reason, manageErr.Error())
			return
		}
		response.Error(w, err, http.StatusInternalServerError)
		return
	}
	response.JSON(w, result)
}

// HandleUnsubscribeSyncedFeed unsubscribes a synced feed on its account.
// @Summary      Unsubscribe a synced feed
// @Description  Unsubscribes on the reader account (FreshRSS deletes the feed's articles there), confirms it from the subscription list and OPML export, then deletes the local copy. Nothing changes when the server cannot confirm.
// @Tags         freshrss
// @Produce      json
// @Param        feed_id  query     int64  true  "Local feed ID"
// @Success      200  {object}  map[string]bool
// @Failure      400  {object}  syncedFeedFailure
// @Failure      409  {object}  syncedFeedFailure
// @Failure      502  {object}  syncedFeedFailure
// @Router       /reader/feeds/unsubscribe [post]
func HandleUnsubscribeSyncedFeed(h *core.Handler, w http.ResponseWriter, r *http.Request) {
	feed, ok := syncedFeedFromQuery(h, w, r)
	if !ok {
		return
	}
	runManaged(w, r, h, feed.SyncProvider, func(ctx context.Context, s *freshrss.BidirectionalSyncService) (any, error) {
		if err := s.UnsubscribeFeed(ctx, feed.ID); err != nil {
			return nil, err
		}
		return map[string]bool{"success": true}, nil
	})
}

type syncedCategoryRequest struct {
	Category string `json:"category"`
	Name     string `json:"name"`
}

// categoryProvider returns the account of a synced category: every feed in
// it must belong to that one account.
func categoryProvider(h *core.Handler, category string) (string, string) {
	feeds, err := h.DB.GetFeeds()
	if err != nil {
		return "", "account_unavailable"
	}
	provider := ""
	for _, feed := range feeds {
		if feed.Category != category {
			continue
		}
		if !feed.IsFreshRSSSource || (provider != "" && feed.SyncProvider != provider) {
			return "", "mixed_category"
		}
		provider = feed.SyncProvider
	}
	if provider == "" {
		return "", "not_found"
	}
	return provider, ""
}

func decodeCategoryRequest(h *core.Handler, w http.ResponseWriter, r *http.Request) (syncedCategoryRequest, string, bool) {
	var req syncedCategoryRequest
	if r.Method != http.MethodPost {
		response.Error(w, nil, http.StatusMethodNotAllowed)
		return req, "", false
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&req); err != nil || req.Category == "" {
		failSynced(w, http.StatusBadRequest, "invalid_request", "a category is required")
		return req, "", false
	}
	provider, reason := categoryProvider(h, req.Category)
	if reason != "" {
		failSynced(w, http.StatusBadRequest, reason, "not a category of one synced account")
		return req, "", false
	}
	return req, provider, true
}

// HandleRenameSyncedCategory renames a category on its reader account.
// @Summary      Rename a synced category
// @Description  Renames the category on the reader account and confirms it from the server. Renaming onto an existing category and renaming the default category are refused.
// @Tags         freshrss
// @Accept       json
// @Produce      json
// @Param        request  body      syncedCategoryRequest  true  "Local category name and new name"
// @Success      200  {object}  freshrss.CategoryOutcome
// @Failure      400  {object}  syncedFeedFailure
// @Failure      409  {object}  syncedFeedFailure
// @Failure      502  {object}  syncedFeedFailure
// @Router       /reader/categories/rename [post]
func HandleRenameSyncedCategory(h *core.Handler, w http.ResponseWriter, r *http.Request) {
	req, provider, ok := decodeCategoryRequest(h, w, r)
	if !ok {
		return
	}
	runManaged(w, r, h, provider, func(ctx context.Context, s *freshrss.BidirectionalSyncService) (any, error) {
		return s.RenameCategory(ctx, req.Category, req.Name)
	})
}

// HandleDeleteSyncedCategory deletes a category on its reader account.
// @Summary      Delete a synced category
// @Description  Deletes the category on the reader account; its subscriptions move to the default category and keep their articles. Confirmed from the server.
// @Tags         freshrss
// @Accept       json
// @Produce      json
// @Param        request  body      syncedCategoryRequest  true  "Local category name"
// @Success      200  {object}  freshrss.CategoryOutcome
// @Failure      400  {object}  syncedFeedFailure
// @Failure      409  {object}  syncedFeedFailure
// @Failure      502  {object}  syncedFeedFailure
// @Router       /reader/categories/delete [post]
func HandleDeleteSyncedCategory(h *core.Handler, w http.ResponseWriter, r *http.Request) {
	req, provider, ok := decodeCategoryRequest(h, w, r)
	if !ok {
		return
	}
	runManaged(w, r, h, provider, func(ctx context.Context, s *freshrss.BidirectionalSyncService) (any, error) {
		return s.DeleteCategory(ctx, req.Category)
	})
}
