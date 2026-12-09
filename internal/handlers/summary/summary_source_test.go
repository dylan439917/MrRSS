package summary

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"MrRSS/internal/ai"
	"MrRSS/internal/database"
	"MrRSS/internal/handlers/core"
	"MrRSS/internal/models"
)

func summarize(t *testing.T, h *core.Handler, body map[string]interface{}) (int, map[string]interface{}) {
	t.Helper()
	payload, _ := json.Marshal(body)
	w := httptest.NewRecorder()
	HandleSummarizeArticle(h, w, httptest.NewRequest(http.MethodPost, "/api/articles/summarize", bytes.NewReader(payload)))
	var out map[string]interface{}
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

func TestSummaryReportsItsSourceAndHonoursARequestedProfile(t *testing.T) {
	db, err := database.NewDB(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.Init(); err != nil {
		t.Fatal(err)
	}
	var calls []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Model string `json:"model"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		calls = append(calls, req.Model)
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"Summary by ` + req.Model + `."}}]}`))
	}))
	defer server.Close()
	endpoint := server.URL + "/v1/chat/completions"
	if _, err := db.CreateAIProfile(&models.AIProfile{Name: "Default", Endpoint: endpoint, Model: "model-a", IsDefault: true}); err != nil {
		t.Fatal(err)
	}
	otherID, err := db.CreateAIProfile(&models.AIProfile{Name: "Other", Endpoint: endpoint, Model: "model-b"})
	if err != nil {
		t.Fatal(err)
	}
	feedID, err := db.AddFeed(&models.Feed{Title: "Feed", URL: "https://feed.example/rss"})
	if err != nil {
		t.Fatal(err)
	}
	article := &models.Article{FeedID: feedID, Title: "Article", URL: "https://feed.example/a", PublishedAt: time.Now()}
	if err := db.SaveArticle(article); err != nil {
		t.Fatal(err)
	}
	var articleID int64
	if err := db.QueryRow("SELECT id FROM articles WHERE url = ?", article.URL).Scan(&articleID); err != nil {
		t.Fatal(err)
	}
	h := core.NewHandler(db, nil, nil, ai.NewProfileProvider(db))
	content := strings.Repeat("This article explains a careful study of local-first software and its trade-offs. ", 6)

	// The configured provider is the local algorithm.
	if err := db.SetSetting("summary_provider", "local"); err != nil {
		t.Fatal(err)
	}
	code, out := summarize(t, h, map[string]interface{}{"article_id": articleID, "content": content})
	if code != http.StatusOK || out["source"] != "local" || out["model"] != nil {
		t.Fatalf("local summary: %d %v", code, out)
	}

	// A saved summary says only that it was saved.
	code, out = summarize(t, h, map[string]interface{}{"article_id": articleID})
	if code != http.StatusOK || out["source"] != "saved" {
		t.Fatalf("saved summary: %d %v", code, out)
	}

	// A requested profile is used even though the provider is local, and
	// replaces the saved summary instead of returning it.
	code, out = summarize(t, h, map[string]interface{}{"article_id": articleID, "content": content, "profile_id": otherID})
	if code != http.StatusOK || out["source"] != "ai" || out["model"] != "model-b" || out["summary"] != "Summary by model-b." {
		t.Fatalf("requested profile: %d %v", code, out)
	}
	stored, _ := db.GetArticleByID(articleID)
	if stored.Summary != "Summary by model-b." {
		t.Fatalf("requested profile summary not saved: %q", stored.Summary)
	}

	// The configured AI profile names its model.
	if err := db.SetSetting("summary_provider", "ai"); err != nil {
		t.Fatal(err)
	}
	code, out = summarize(t, h, map[string]interface{}{"article_id": articleID, "content": content})
	if code != http.StatusOK || out["source"] != "ai" || out["model"] != "model-a" {
		t.Fatalf("configured profile: %d %v", code, out)
	}
	if strings.Join(calls, ",") != "model-b,model-a" {
		t.Fatalf("provider calls = %v", calls)
	}

	// Unknown or invalid profiles are rejected before anything is called.
	for _, id := range []int64{9999, -1} {
		if code, _ := summarize(t, h, map[string]interface{}{"article_id": articleID, "profile_id": id}); code != http.StatusBadRequest {
			t.Fatalf("profile %d: status %d", id, code)
		}
	}
	if len(calls) != 2 {
		t.Fatalf("rejected requests called the provider: %v", calls)
	}
}
