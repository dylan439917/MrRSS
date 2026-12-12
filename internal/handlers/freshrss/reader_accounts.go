package freshrss

import (
	"MrRSS/internal/utils/redact"
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"MrRSS/internal/freshrss"
	"MrRSS/internal/handlers/core"
	"MrRSS/internal/handlers/response"
	"MrRSS/internal/rsshub"
)

// ReaderAccount is a place a subscription can be added to.
type ReaderAccount struct {
	ID   string `json:"id"`   // "local", "freshrss" or "miniflux"
	Kind string `json:"kind"` // same values
	// Name identifies the account to the user: username and server host.
	Name string `json:"name"`
	// CanSubscribe is true where adding subscriptions has been verified.
	CanSubscribe bool `json:"can_subscribe"`
}

// Providers whose subscription management was verified against the server.
var subscribableProviders = map[string]bool{"freshrss": true}

// HandleReaderAccounts lists the places a new subscription can go.
// @Summary      Subscription accounts
// @Description  The local library and each enabled reader account, with whether subscriptions can be added to it. The first entry is the default choice.
// @Tags         freshrss
// @Produce      json
// @Success      200  {array}  ReaderAccount
// @Router       /reader/accounts [get]
func HandleReaderAccounts(h *core.Handler, w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		response.Error(w, nil, http.StatusMethodNotAllowed)
		return
	}
	local := ReaderAccount{ID: "local", Kind: "local", Name: "MrRSS", CanSubscribe: true}
	remote := []ReaderAccount{}
	for _, provider := range []string{"freshrss", "miniflux"} {
		if enabled, _ := h.DB.GetSetting(provider + "_enabled"); enabled != "true" {
			continue
		}
		serverURL, username, password, err := h.DB.GetReaderConfig(provider)
		if err != nil || serverURL == "" || username == "" || password == "" {
			continue
		}
		name := username
		if parsed, err := url.Parse(serverURL); err == nil && parsed.Host != "" {
			name = username + " @ " + parsed.Host
		}
		remote = append(remote, ReaderAccount{ID: provider, Kind: provider, Name: name, CanSubscribe: subscribableProviders[provider]})
	}
	// A connected FreshRSS account is the default destination.
	accounts := []ReaderAccount{}
	for _, account := range remote {
		if account.CanSubscribe {
			accounts = append(accounts, account)
		}
	}
	accounts = append(accounts, local)
	for _, account := range remote {
		if !account.CanSubscribe {
			accounts = append(accounts, account)
		}
	}
	response.JSON(w, accounts)
}

// readerFailure is the error body of the /reader endpoints. Reason is a
// stable key the interface translates; Message is English detail.
type readerFailure struct {
	Success bool   `json:"success"`
	Reason  string `json:"reason"`
	Message string `json:"message"`
}

func fail(w http.ResponseWriter, status int, reason, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(readerFailure{Reason: reason, Message: message})
}

func readerService(h *core.Handler, w http.ResponseWriter, account string) *freshrss.BidirectionalSyncService {
	if !subscribableProviders[account] {
		fail(w, http.StatusBadRequest, "account_unsupported", "subscriptions cannot be managed for this account")
		return nil
	}
	service, err := freshrss.NewServiceForAccount(h.DB, account)
	if err != nil {
		fail(w, http.StatusBadRequest, "account_unavailable", err.Error())
		return nil
	}
	return service
}

// HandleReaderCategories lists an account's categories, read live.
// @Summary      Account categories
// @Description  Categories of a reader account, read from the server, including empty ones. Article labels are not included.
// @Tags         freshrss
// @Produce      json
// @Param        account  query     string  true  "Account ID (freshrss)"
// @Success      200  {array}   freshrss.Folder
// @Failure      400  {object}  readerFailure  "Unknown or disabled account (reason)"
// @Failure      502  {object}  readerFailure  "The server could not be reached or refused the credentials (reason)"
// @Router       /reader/categories [get]
func HandleReaderCategories(h *core.Handler, w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		response.Error(w, nil, http.StatusMethodNotAllowed)
		return
	}
	service := readerService(h, w, r.URL.Query().Get("account"))
	if service == nil {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	folders, err := service.ListRemoteFolders(ctx)
	if err != nil {
		log.Printf("[Reader] Listing categories: %v", err)
		reason, message := readerError(err)
		fail(w, http.StatusBadGateway, reason, message)
		return
	}
	response.JSON(w, folders)
}

// readerError names the cause of a server or network failure without
// exposing addresses or credentials.
func readerError(err error) (reason, message string) {
	switch {
	case freshrss.ErrLoginFailed(err):
		return "login_failed", "signing in to the account failed: check the server address, username and API password"
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout", "the server did not answer in time"
	case errors.Is(err, freshrss.ErrServerRejected):
		return "rejected", "the server rejected the subscription: it may be unable to reach this address, or the address is not a feed"
	case errors.Is(err, freshrss.ErrNotConfirmed):
		return "not_confirmed", "the server did not confirm the subscription; nothing was added"
	default:
		return "unreachable", "the server could not be reached"
	}
}

// HandleAddReaderSubscription subscribes on a reader account.
// @Summary      Add a subscription to a reader account
// @Description  Subscribes on the server, reads the subscription list back to confirm it, and saves the subscription locally with the server's ID. Success is reported only for a subscription the server lists. An rsshub:// route is sent as the full address of the configured RSSHub instance, access key included (reasons rsshub_disabled, rsshub_route_not_found, rsshub_denied).
// @Tags         freshrss
// @Accept       json
// @Produce      json
// @Param        request  body      object  true  "Subscription (account, url, title, category)"
// @Success      200  {object}  freshrss.RemoteSubscriptionResult
// @Failure      400  {object}  readerFailure  "Invalid request or account (reason)"
// @Failure      409  {object}  freshrss.RemoteSubscriptionResult  "Already subscribed (existing_remote_id, existing_local_feed_id)"
// @Failure      502  {object}  readerFailure  "The server rejected or did not confirm the subscription (reason)"
// @Router       /reader/subscriptions [post]
func HandleAddReaderSubscription(h *core.Handler, w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		response.Error(w, nil, http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Account  string `json:"account"`
		URL      string `json:"url"`
		Title    string `json:"title"`
		Category string `json:"category"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&req); err != nil {
		fail(w, http.StatusBadRequest, "invalid_request", "invalid request")
		return
	}
	req.URL = strings.TrimSpace(req.URL)
	if rsshub.IsRSSHubURL(req.URL) {
		// The server fetches the feed itself: give it the full address.
		full, reason, message := rsshubFeedURL(h, req.URL)
		if reason != "" {
			fail(w, http.StatusBadRequest, reason, message)
			return
		}
		req.URL = full
	}
	parsed, err := url.Parse(req.URL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		fail(w, http.StatusBadRequest, "invalid_url", "enter an http or https feed address")
		return
	}
	service := readerService(h, w, req.Account)
	if service == nil {
		return
	}
	// One writer per account: a sync running at the same time could save the
	// new subscription twice.
	var release func()
	for deadline := time.Now().Add(30 * time.Second); ; {
		var acquired bool
		if release, acquired = freshrss.AcquireSync(h.DB, req.Account); acquired {
			break
		}
		if time.Now().After(deadline) {
			fail(w, http.StatusConflict, "sync_running", "a sync is running; try again in a moment")
			return
		}
		select {
		case <-r.Context().Done():
			return
		case <-time.After(500 * time.Millisecond):
		}
	}
	defer release()

	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()
	result, err := service.AddRemoteSubscription(ctx, freshrss.RemoteSubscriptionRequest{URL: req.URL, Title: req.Title, Category: req.Category})
	if result != nil {
		result.URL = redact.String(result.URL) // may carry an RSSHub key
	}
	switch {
	case errors.Is(err, freshrss.ErrAlreadySubscribed):
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusConflict)
		_ = json.NewEncoder(w).Encode(result)
	case err != nil && result != nil:
		// Added on the server, but the local copy failed: the next sync adds it.
		log.Printf("[Reader] Subscription %s added on the server; local save failed: %v", result.RemoteID, err)
		result.Warning = "added on the server; it will appear after the next sync"
		response.JSON(w, result)
	case err != nil:
		log.Printf("[Reader] Adding a subscription failed: %v", err)
		reason, message := readerError(err)
		fail(w, http.StatusBadGateway, reason, message)
	default:
		if result.ArticlesLoaded == 0 {
			// The server may still be fetching the new feed; pull it again shortly.
			account, remoteID := req.Account, result.RemoteID
			time.AfterFunc(firstArticlesRetry, func() {
				if err := freshrss.StartSync(context.Background(), h.DB, account, remoteID); err != nil {
					log.Printf("[Reader] Loading articles of the new subscription later: %v", err)
				}
			})
		}
		response.JSON(w, result)
	}
}

// rsshubFeedURL turns an rsshub:// route into the address of the configured
// RSSHub instance, access key included: a reader server stores and fetches
// that address. The route is checked first when a key is configured (as for
// local RSSHub feeds); a definite "not found" or "denied" stops here, while a
// network failure is left to the server, which may reach RSSHub when this
// device cannot.
func rsshubFeedURL(h *core.Handler, address string) (full, reason, message string) {
	route := strings.TrimLeft(strings.TrimSpace(rsshub.ExtractRoute(address)), "/")
	if route == "" {
		return "", "invalid_url", "an RSSHub route is required"
	}
	if enabled, _ := h.DB.GetSetting("rsshub_enabled"); enabled != "true" {
		return "", "rsshub_disabled", "turn on RSSHub in Settings first"
	}
	endpoint, _ := h.DB.GetSetting("rsshub_endpoint")
	if endpoint == "" {
		endpoint = "https://rsshub.app"
	}
	if parsed, err := url.Parse(endpoint); err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return "", "rsshub_disabled", "the RSSHub address in Settings is not valid"
	}
	key, _ := h.DB.GetEncryptedSetting("rsshub_api_key")
	client := rsshub.NewClient(endpoint, key)
	if key != "" {
		err := client.ValidateRoute(route)
		switch {
		case errors.Is(err, rsshub.ErrRouteNotFound):
			return "", "rsshub_route_not_found", "RSSHub has no such route"
		case errors.Is(err, rsshub.ErrAccessDenied):
			return "", "rsshub_denied", "RSSHub refused the access key"
		case err != nil:
			log.Printf("[Reader] Checking the RSSHub route from this device failed; leaving it to the server: %v", err)
		}
	}
	return client.BuildURL(route), "", ""
}

// How long after a subscription without articles to pull them again.
var firstArticlesRetry = 15 * time.Second
