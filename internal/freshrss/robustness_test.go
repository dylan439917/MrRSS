package freshrss

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"MrRSS/internal/database"
)

// A library of three synced feeds with read and starred articles, built by a
// healthy sync; then the server misbehaves and nothing local may be lost.

type flakyReader struct {
	mu      sync.Mutex
	subs    []Subscription
	items   map[string][]map[string]any // stream ID -> items
	starred []map[string]any
	read    []map[string]any
	// fault, when set, answers a request instead of the normal handler;
	// returning false lets the request through.
	fault func(w http.ResponseWriter, r *http.Request, path string) bool
	// tagEdits records edit-tag requests as "a=<tag> i=<n ids>" / "r=...".
	tagEdits []string
}

func item(feed string, n int, read, starred bool) map[string]any {
	categories := []string{"user/-/state/com.google/reading-list"}
	if read {
		categories = append(categories, "user/-/state/com.google/read")
	}
	if starred {
		categories = append(categories, "user/-/state/com.google/starred")
	}
	return map[string]any{
		"id":         fmt.Sprintf("tag:google.com,2005:reader/item/%s-%d", strings.TrimPrefix(feed, "feed/"), n),
		"title":      fmt.Sprintf("%s post %d", feed, n),
		"canonical":  []map[string]string{{"href": fmt.Sprintf("https://site.example/%s/%d", strings.TrimPrefix(feed, "feed/"), n)}},
		"published":  time.Date(2026, 12, 1, n, 0, 0, 0, time.UTC).Unix(),
		"origin":     map[string]string{"streamId": feed},
		"categories": categories,
		"summary":    map[string]string{"content": "body"},
	}
}

func newFlakyReader() *flakyReader {
	f := &flakyReader{items: map[string][]map[string]any{}}
	for i, category := range []string{"Tech", "News", "News"} {
		id := fmt.Sprintf("feed/%d", i+1)
		f.subs = append(f.subs, Subscription{ID: id, Title: fmt.Sprintf("Feed %d", i+1), URL: fmt.Sprintf("https://site.example/%d/rss", i+1),
			Categories: []Category{{ID: folderID(category), Label: category}}})
		for n := 0; n < 4; n++ {
			it := item(id, n, n%2 == 0, n == 1)
			f.items[id] = append(f.items[id], it)
			if n%2 == 0 {
				f.read = append(f.read, it)
			}
			if n == 1 {
				f.starred = append(f.starred, it)
			}
		}
	}
	return f
}

// page serves items two at a time, the way large streams are paged.
func page(w http.ResponseWriter, r *http.Request, items []map[string]any) {
	start := 0
	fmt.Sscan(r.URL.Query().Get("c"), &start)
	end := min(start+2, len(items))
	body := map[string]any{"items": items[start:end]}
	if end < len(items) {
		body["continuation"] = fmt.Sprint(end)
	}
	_ = json.NewEncoder(w).Encode(body)
}

func (f *flakyReader) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	_ = r.ParseForm()
	path := strings.TrimPrefix(r.URL.Path, "/api/greader.php")
	if f.fault != nil && f.fault(w, r, path) {
		return
	}
	switch {
	case path == "/accounts/ClientLogin":
		fmt.Fprint(w, "SID=x\nAuth=tester/abc\n")
	case path == "/reader/api/0/token":
		fmt.Fprint(w, "token")
	case path == "/reader/api/0/subscription/list":
		_ = json.NewEncoder(w).Encode(map[string]any{"subscriptions": f.subs})
	case path == "/reader/api/0/subscription/export":
		fmt.Fprint(w, `<?xml version="1.0"?><opml version="2.0"><body>`)
		for _, sub := range f.subs {
			fmt.Fprintf(w, `<outline type="rss" xmlUrl="%s"/>`, sub.URL)
		}
		fmt.Fprint(w, `</body></opml>`)
	case path == "/reader/api/0/tag/list":
		fmt.Fprint(w, `{"tags":[]}`)
	case strings.HasPrefix(path, "/reader/api/0/stream/contents/"):
		stream := strings.TrimPrefix(path, "/reader/api/0/stream/contents/")
		switch stream {
		case "user/-/state/com.google/starred":
			page(w, r, f.starred)
		case "user/-/state/com.google/read":
			// Like FreshRSS: there is no such stream.
			w.WriteHeader(http.StatusBadRequest)
			fmt.Fprint(w, "Bad Request!")
		case "user/-/state/com.google/reading-list":
			if r.URL.Query().Get("it") != "user/-/state/com.google/read" {
				w.WriteHeader(http.StatusNotImplemented)
				return
			}
			page(w, r, f.read)
		default:
			page(w, r, f.items[stream])
		}
	case path == "/reader/api/0/edit-tag":
		f.tagEdits = append(f.tagEdits, fmt.Sprintf("a=%s r=%s i=%d", r.PostForm.Get("a"), r.PostForm.Get("r"), len(r.PostForm["i"])))
		fmt.Fprint(w, "OK")
	case path == "/reader/api/0/subscription/edit":
		fmt.Fprint(w, "OK")
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

// snapshot is everything a user would miss if a sync lost it.
type snapshot struct {
	Feeds, Articles, Read, Favorites int
	Layout, States, Edits            string
}

func takeSnapshot(t *testing.T, db *database.DB) snapshot {
	t.Helper()
	var s snapshot
	for query, into := range map[string]*int{
		"SELECT COUNT(*) FROM feeds":                          &s.Feeds,
		"SELECT COUNT(*) FROM articles":                       &s.Articles,
		"SELECT COUNT(*) FROM articles WHERE is_read = 1":     &s.Read,
		"SELECT COUNT(*) FROM articles WHERE is_favorite = 1": &s.Favorites,
	} {
		if err := db.QueryRow(query).Scan(into); err != nil {
			t.Fatal(err)
		}
	}
	for query, into := range map[string]*string{
		"SELECT COALESCE(group_concat(title || '@' || category || '@' || freshrss_stream_id, '|'), '') FROM (SELECT * FROM feeds ORDER BY id)": &s.Layout,
		"SELECT COALESCE(group_concat(feed_id || state, '|'), '') FROM reader_feed_remote_state":                                               &s.States,
		"SELECT COALESCE(group_concat(feed_id || state || title, '|'), '') FROM reader_operation_queue":                                        &s.Edits,
	} {
		if err := db.QueryRow(query).Scan(into); err != nil {
			t.Fatal(err)
		}
	}
	return s
}

func healthyLibrary(t *testing.T) (*flakyReader, *BidirectionalSyncService, *database.DB) {
	t.Helper()
	f := newFlakyReader()
	server := httptest.NewServer(f)
	t.Cleanup(server.Close)
	db, err := database.NewDB(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := db.Init(); err != nil {
		t.Fatal(err)
	}
	s := NewBidirectionalSyncServiceForProvider(server.URL, "tester", "secret", "freshrss", db)
	if _, err := s.Sync(context.Background()); err != nil {
		t.Fatalf("healthy sync: %v", err)
	}
	snap := takeSnapshot(t, db)
	if snap.Feeds != 3 || snap.Articles != 12 || snap.Read != 6 || snap.Favorites != 3 {
		t.Fatalf("library not built as expected: %+v", snap)
	}
	return f, s, db
}

func TestSyncNeverLosesLocalDataWhenTheServerMisbehaves(t *testing.T) {
	html := func(w http.ResponseWriter) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, "<!DOCTYPE html><html><body>Please sign in</body></html>")
	}
	faults := map[string]func(w http.ResponseWriter, r *http.Request, path string) bool{
		"login answered by a proxy error": func(w http.ResponseWriter, _ *http.Request, path string) bool {
			if path == "/accounts/ClientLogin" {
				w.WriteHeader(http.StatusBadGateway)
				return true
			}
			return false
		},
		"subscription list is an HTML sign-in page": func(w http.ResponseWriter, _ *http.Request, path string) bool {
			if path == "/reader/api/0/subscription/list" {
				html(w)
				return true
			}
			return false
		},
		"subscription list is empty": func(w http.ResponseWriter, _ *http.Request, path string) bool {
			if path == "/reader/api/0/subscription/list" {
				fmt.Fprint(w, `{"subscriptions":[]}`)
				return true
			}
			return false
		},
		"subscription list is cut off": func(w http.ResponseWriter, _ *http.Request, path string) bool {
			if path == "/reader/api/0/subscription/list" {
				fmt.Fprint(w, `{"subscriptions":[{"id":"feed/1","title":"Feed 1","url":"https://site.ex`)
				return true
			}
			return false
		},
		"two feeds missing and the export fails": func(w http.ResponseWriter, _ *http.Request, path string) bool {
			switch path {
			case "/reader/api/0/subscription/list":
				fmt.Fprint(w, `{"subscriptions":[{"id":"feed/1","title":"Feed 1","url":"https://site.example/1/rss","categories":[{"id":"user/-/label/Tech","label":"Tech"}]}]}`)
				return true
			case "/reader/api/0/subscription/export":
				w.WriteHeader(http.StatusBadGateway)
				return true
			}
			return false
		},
		"two feeds missing and the export is an HTML page": func(w http.ResponseWriter, _ *http.Request, path string) bool {
			switch path {
			case "/reader/api/0/subscription/list":
				fmt.Fprint(w, `{"subscriptions":[{"id":"feed/1","title":"Feed 1","url":"https://site.example/1/rss","categories":[{"id":"user/-/label/Tech","label":"Tech"}]}]}`)
				return true
			case "/reader/api/0/subscription/export":
				html(w)
				return true
			}
			return false
		},
		"article paging fails on the second page": func(w http.ResponseWriter, r *http.Request, path string) bool {
			if strings.HasPrefix(path, "/reader/api/0/stream/contents/feed/") && r.URL.Query().Get("c") != "" {
				w.WriteHeader(http.StatusInternalServerError)
				return true
			}
			return false
		},
		"starred list is an HTML page": func(w http.ResponseWriter, _ *http.Request, path string) bool {
			if strings.HasSuffix(path, "/state/com.google/starred") {
				html(w)
				return true
			}
			return false
		},
		"read list stops paging": func(w http.ResponseWriter, r *http.Request, path string) bool {
			if r.URL.Query().Get("it") == "user/-/state/com.google/read" && r.URL.Query().Get("c") != "" {
				w.WriteHeader(http.StatusServiceUnavailable)
				return true
			}
			return false
		},
		"the server stops answering": func(_ http.ResponseWriter, r *http.Request, path string) bool {
			if path == "/reader/api/0/subscription/list" {
				select {
				case <-r.Context().Done():
				case <-time.After(5 * time.Second):
				}
				return true
			}
			return false
		},
	}
	for name, fault := range faults {
		t.Run(name, func(t *testing.T) {
			f, s, db := healthyLibrary(t)
			before := takeSnapshot(t, db)
			f.mu.Lock()
			f.fault = fault
			f.mu.Unlock()
			_, err := s.syncWithTimeout(context.Background(), 2*time.Second, 2*time.Second)
			after := takeSnapshot(t, db)
			if after != before {
				t.Fatalf("local data changed:\nbefore %+v\nafter  %+v", before, after)
			}
			// An empty list, or an export that cannot confirm removals, is
			// not an error: the sync just decides nothing about those feeds.
			undecided := name == "subscription list is empty" || strings.HasPrefix(name, "two feeds missing")
			if err == nil && !undecided {
				t.Fatal("the failure was not reported")
			}
		})
	}
}

func TestReadAndStarredChangesMadeElsewhereArriveAfterAHealthySync(t *testing.T) {
	// The other half of the guarantee: when the server is healthy, its
	// changes do reach MrRSS (FreshRSS is authoritative).
	f, s, db := healthyLibrary(t)
	f.mu.Lock()
	first := f.items["feed/1"][1] // starred, unread
	first["categories"] = []string{"user/-/state/com.google/reading-list", "user/-/state/com.google/read"}
	f.starred = f.starred[1:]
	f.read = append(f.read, first)
	f.mu.Unlock()
	if _, err := s.Sync(context.Background()); err != nil {
		t.Fatal(err)
	}
	var read, favorite bool
	if err := db.QueryRow("SELECT is_read, is_favorite FROM articles WHERE url = 'https://site.example/1/1'").Scan(&read, &favorite); err != nil {
		t.Fatal(err)
	}
	if !read || favorite {
		t.Fatalf("read %v favorite %v: the server's change did not arrive", read, favorite)
	}
}

func TestAHealthySyncAgainstFreshRSSSucceeds(t *testing.T) {
	// FreshRSS serves read items only as the filtered reading list; asking
	// for a "read" stream failed every sync.
	_, s, _ := healthyLibrary(t)
	result, err := s.Sync(context.Background())
	if err != nil || !result.PullSuccess || !result.PushSuccess {
		t.Fatalf("result %+v, err %v", result, err)
	}
}

func TestSyncSendsOnlyQueuedChanges(t *testing.T) {
	f, s, db := healthyLibrary(t)
	ctx := context.Background()
	// Changed on another device after the pull: read and starred on the
	// server, still unread and not starred here.
	if _, err := db.Exec("UPDATE articles SET is_read = 0, is_favorite = 0 WHERE url = 'https://site.example/2/0'"); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	for _, it := range f.items["feed/2"] {
		if it["canonical"].([]map[string]string)[0]["href"] == "https://site.example/2/0" {
			f.starred = append(f.starred, it)
		}
	}
	f.tagEdits = nil
	f.mu.Unlock()
	// Marked read here without the queue, as automatic mark-as-read does.
	if _, err := db.Exec("UPDATE articles SET is_read = 1 WHERE url = 'https://site.example/3/3'"); err != nil {
		t.Fatal(err)
	}
	// Starred here by the user: queued.
	var id int64
	if err := db.QueryRow("SELECT id FROM articles WHERE url = 'https://site.example/1/3'").Scan(&id); err != nil {
		t.Fatal(err)
	}
	if err := db.EnqueueSyncChange(id, "https://site.example/1/3", database.SyncActionStar); err != nil {
		t.Fatal(err)
	}
	if err := s.client.Login(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := s.pushToServer(ctx); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if strings.Join(f.tagEdits, ";") != "a=user/-/state/com.google/starred r= i=1" {
		t.Fatalf("edit-tag requests %q: only the queued star may be sent", f.tagEdits)
	}
}
