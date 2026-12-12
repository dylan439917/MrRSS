package freshrss

import (
	"MrRSS/internal/database"
	"MrRSS/internal/freshrss"
	"MrRSS/internal/handlers/core"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestProviderStatusAndSyncBoundaries(t *testing.T) {
	db, err := database.NewDB(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.Init(); err != nil {
		t.Fatal(err)
	}
	h := &core.Handler{DB: db}
	for _, provider := range []string{"freshrss", "miniflux"} {
		if err := db.SetSetting(provider+"_last_sync_time", map[string]string{"freshrss": "2026-09-12T01:00:00Z", "miniflux": "2026-09-12T02:00:00Z"}[provider]); err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		HandleSyncStatus(h, w, httptest.NewRequest(http.MethodGet, "/api/"+provider+"/status", nil))
		var body map[string]interface{}
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		want, _ := db.GetSetting(provider + "_last_sync_time")
		if body["last_sync_time"] != want {
			t.Fatal("status used other provider settings")
		}
		if body["is_syncing"] != false {
			t.Fatal("expected provider sync to be idle")
		}
		release, _ := freshrss.AcquireSync(db, provider)

		w = httptest.NewRecorder()
		HandleSyncStatus(h, w, httptest.NewRequest(http.MethodGet, "/api/"+provider+"/status", nil))
		release()
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if body["is_syncing"] != true || freshrss.IsSyncRunning(db, map[string]string{"freshrss": "miniflux", "miniflux": "freshrss"}[provider]) {
			t.Fatal("running sync status must be scoped to its provider")
		}
	}
	if err := db.SetSetting("freshrss_enabled", "true"); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	HandleSync(h, w, httptest.NewRequest(http.MethodPost, "/api/miniflux/sync", nil))
	if w.Code != http.StatusBadRequest {
		t.Fatal("disabled Miniflux was enabled by FreshRSS setting")
	}
}

func TestSyncStatusCountsUnsentFeedEdits(t *testing.T) {
	db, err := database.NewDB(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.Init(); err != nil {
		t.Fatal(err)
	}
	for i, state := range []database.ReaderOperationState{database.ReaderOperationPending, database.ReaderOperationFailed} {
		edit, err := db.SaveReaderFeedEdit(database.ReaderFeedEdit{Provider: "freshrss", FeedID: int64(i + 1), RemoteID: "feed/1", SetTitle: true, Title: "x"})
		if err != nil {
			t.Fatal(err)
		}
		if state == database.ReaderOperationFailed {
			if err := db.MarkReaderFeedEdit(edit.ID, state, "rejected"); err != nil {
				t.Fatal(err)
			}
		}
	}
	w := httptest.NewRecorder()
	HandleSyncStatus(&core.Handler{DB: db}, w, httptest.NewRequest(http.MethodGet, "/api/freshrss/status", nil))
	var body map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["pending_changes"] != float64(1) || body["failed_items"] != float64(1) {
		t.Fatalf("status %v", body)
	}
}
