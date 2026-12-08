package feed

import (
	"net/http"

	"MrRSS/internal/handlers/core"
	"MrRSS/internal/handlers/response"
)

// HandleFeedMediaStats reports the attachments of each feed's recent articles.
// @Summary      Get feed media statistics
// @Description  For each feed with articles, count how many of its most recent articles (up to 30) carry an audio or video attachment. Clients use this to suggest how a feed is best displayed.
// @Tags         feeds
// @Produce      json
// @Success      200  {object}  map[string]database.FeedMediaStats  "Statistics keyed by feed ID"
// @Failure      405  {object}  map[string]string  "Method not allowed"
// @Failure      500  {object}  map[string]string  "Internal server error"
// @Router       /feeds/media-stats [get]
func HandleFeedMediaStats(h *core.Handler, w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		response.Error(w, nil, http.StatusMethodNotAllowed)
		return
	}
	stats, err := h.DB.GetFeedMediaStats(r.Context())
	if err != nil {
		response.Error(w, err, http.StatusInternalServerError)
		return
	}
	response.JSON(w, stats)
}
