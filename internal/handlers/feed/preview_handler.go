package feed

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"MrRSS/internal/handlers/core"
	"MrRSS/internal/handlers/response"
	"MrRSS/internal/localtext"
	"MrRSS/internal/models"
	"MrRSS/internal/rsshub"
	"MrRSS/internal/utils/textutil"
	"MrRSS/internal/utils/urlutil"
)

type feedPreviewInput struct {
	URL          string `json:"url"`
	Title        string `json:"title"`
	ProxyEnabled bool   `json:"proxy_enabled"`
	ProxyURL     string `json:"proxy_url"`
}

func (input feedPreviewInput) source() (*models.Feed, error) {
	normalized := urlutil.NormalizeFeedURL(strings.TrimSpace(input.URL))
	parsed, err := url.Parse(normalized)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https" && !rsshub.IsRSSHubURL(normalized)) {
		return nil, fmt.Errorf("preview requires an HTTP, HTTPS, or RSSHub feed URL")
	}
	return &models.Feed{URL: normalized, ProxyEnabled: input.ProxyEnabled, ProxyURL: input.ProxyURL}, nil
}

// @Summary      Preview a feed before subscribing
// @Description  Fetch an HTTP, HTTPS or RSSHub feed and return its title, description and newest articles without saving anything.
// @Tags         feeds
// @Accept       json
// @Produce      json
// @Param        request  body      object  true  "Preview request (url, title, proxy_enabled, proxy_url)"
// @Success      200  {object}  feed.Preview
// @Failure      400  {object}  response.APIResponse  "Invalid request or unsupported URL"
// @Failure      502  {object}  response.APIResponse  "The feed could not be loaded"
// @Router       /feeds/preview [post]
func HandlePreviewFeed(h *core.Handler, w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		response.Error(w, nil, http.StatusMethodNotAllowed)
		return
	}
	var input feedPreviewInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&input); err != nil {
		response.Error(w, fmt.Errorf("invalid preview request"), http.StatusBadRequest)
		return
	}
	source, err := input.source()
	if err != nil {
		response.Error(w, err, http.StatusBadRequest)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	preview, err := h.Fetcher.PreviewSubscription(ctx, source)
	if err != nil {
		response.Error(w, fmt.Errorf("could not load feed preview"), http.StatusBadGateway)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	response.JSON(w, preview)
}

// @Summary      Suggest a category for a feed
// @Description  Suggest one of the existing categories for a feed from its title and, when a URL is given, its fetched metadata. Runs on the device.
// @Tags         feeds
// @Accept       json
// @Produce      json
// @Param        request  body      object  true  "Suggestion request (url, title, proxy_enabled, proxy_url)"
// @Success      200  {object}  map[string]string  "Suggested category (category; empty when none fits)"
// @Failure      400  {object}  response.APIResponse  "Invalid request or unsupported URL"
// @Failure      502  {object}  response.APIResponse  "The feed could not be loaded"
// @Router       /feeds/suggest-category [post]
func HandleSuggestFeedCategory(h *core.Handler, w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		response.Error(w, nil, http.StatusMethodNotAllowed)
		return
	}
	var input feedPreviewInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&input); err != nil {
		response.Error(w, fmt.Errorf("invalid category suggestion request"), http.StatusBadRequest)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	sample := localtext.FeedSample{Title: localtext.Limit(strings.TrimSpace(input.Title), 300)}
	if input.URL != "" {
		source, err := input.source()
		if err != nil {
			response.Error(w, err, http.StatusBadRequest)
			return
		}
		parsed, err := h.Fetcher.ParseFeedWithFeed(ctx, source, false)
		if err != nil {
			response.Error(w, fmt.Errorf("could not load feed metadata"), http.StatusBadGateway)
			return
		}
		sample.Title = strings.TrimSpace(sample.Title + " " + localtext.Limit(parsed.Title, 300))
		sample.Description = textutil.ArticlePlainText(localtext.Limit(parsed.Description, 1500))
		var titles []string
		for _, item := range parsed.Items[:min(len(parsed.Items), 6)] {
			titles = append(titles, localtext.Limit(item.Title, 200))
		}
		sample.RecentTitles = strings.Join(titles, " ")
	}
	suggestion, err := h.DB.SuggestFeedCategory(ctx, sample)
	if err != nil {
		response.Error(w, fmt.Errorf("could not suggest a category"), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	response.JSON(w, map[string]string{"category": suggestion})
}
