package freshrss

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"MrRSS/internal/database"
)

// fakeReader is a minimal Google Reader server that behaves like FreshRSS
// where it matters: "OK" bodies, categories created by subscribe, 400 on
// rejection.
type fakeReader struct {
	mu        sync.Mutex
	subs      []Subscription
	folders   []string
	nextID    int
	onEdit    func(r *http.Request, f *fakeReader) (status int, body string)
	deleted   []string
	subscribe int
	// hidden are subscribed but left out of the list, like FreshRSS's
	// hidden priority; the OPML export still has them.
	hidden []Subscription
	// exportStatus, when set, fails the OPML export.
	exportStatus int
	// defaultName is the default category's name ("Uncategorized" if empty).
	defaultName string
}

func (f *fakeReader) defaultCategory() string {
	if f.defaultName != "" {
		return f.defaultName
	}
	return "Uncategorized"
}

func (f *fakeReader) addFolder(name string) {
	for _, existing := range f.folders {
		if existing == name {
			return
		}
	}
	f.folders = append(f.folders, name)
}

// subscribeOK behaves like a successful FreshRSS subscribe.
func subscribeOK(storedURL string) func(r *http.Request, f *fakeReader) (int, string) {
	return func(r *http.Request, f *fakeReader) (int, string) {
		url := strings.TrimPrefix(r.PostForm.Get("s"), "feed/")
		if storedURL != "" {
			url = storedURL
		}
		category := f.defaultCategory()
		if a := r.PostForm.Get("a"); a != "" {
			category = folderName(a)
			f.addFolder(category)
		}
		title := r.PostForm.Get("t")
		if title == "" {
			title = "Discovered title"
		}
		f.nextID++
		f.subs = append(f.subs, Subscription{ID: fmt.Sprintf("feed/%d", f.nextID), Title: title, URL: url,
			Categories: []Category{{ID: folderID(category), Label: category}}})
		return 200, "OK"
	}
}

func (f *fakeReader) handler(t *testing.T) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		_ = r.ParseForm()
		path := strings.TrimPrefix(r.URL.Path, "/api/greader.php")
		switch {
		case path == "/accounts/ClientLogin":
			fmt.Fprint(w, "SID=x\nAuth=tester/abc\n")
		case path == "/reader/api/0/token":
			fmt.Fprint(w, "write-token")
		case path == "/reader/api/0/subscription/list":
			_ = json.NewEncoder(w).Encode(map[string]any{"subscriptions": f.subs})
		case path == "/reader/api/0/tag/list":
			tags := []map[string]string{{"id": "user/-/state/com.google/starred"}, {"id": "user/-/label/A label", "type": "tag"}}
			for _, name := range f.folders {
				tags = append(tags, map[string]string{"id": folderID(name), "type": "folder"})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"tags": tags})
		case path == "/reader/api/0/subscription/edit":
			f.subscribe++
			status, body := f.onEdit(r, f)
			w.WriteHeader(status)
			fmt.Fprint(w, body)
		case path == "/reader/api/0/disable-tag":
			name := folderName(r.PostForm.Get("s"))
			f.deleted = append(f.deleted, name)
			kept := f.folders[:0]
			for _, folder := range f.folders {
				if folder != name {
					kept = append(kept, folder)
				}
			}
			f.folders = kept
			for i := range f.subs {
				if subscriptionCategory(f.subs[i]) == name {
					f.subs[i].Categories = []Category{{ID: folderID(f.defaultCategory()), Label: f.defaultCategory()}}
				}
			}
			fmt.Fprint(w, "OK")
		case path == "/reader/api/0/rename-tag":
			from, to := folderName(r.PostForm.Get("s")), folderName(r.PostForm.Get("dest"))
			exists := false
			for _, folder := range f.folders {
				exists = exists || folder == to
			}
			if !exists { // FreshRSS ignores a rename onto an existing name
				for i, folder := range f.folders {
					if folder == from {
						f.folders[i] = to
					}
				}
				for i := range f.subs {
					if subscriptionCategory(f.subs[i]) == from {
						f.subs[i].Categories = []Category{{ID: folderID(to), Label: to}}
					}
				}
			}
			fmt.Fprint(w, "OK")
		case path == "/reader/api/0/subscription/export":
			if f.exportStatus != 0 {
				w.WriteHeader(f.exportStatus)
				return
			}
			fmt.Fprint(w, `<?xml version="1.0"?><opml version="2.0"><body><outline text="All">`)
			for _, sub := range append(append([]Subscription{}, f.subs...), f.hidden...) {
				fmt.Fprintf(w, `<outline text="x" type="rss" xmlUrl="%s"/>`, sub.URL)
			}
			fmt.Fprint(w, `</outline></body></opml>`)
		case strings.HasPrefix(path, "/reader/api/0/stream/contents"):
			fmt.Fprint(w, `{"items":[]}`)
		default:
			t.Errorf("unexpected request %s", r.URL.Path)
			w.WriteHeader(404)
		}
	})
}

func newRemoteTest(t *testing.T, f *fakeReader) (*BidirectionalSyncService, *database.DB) {
	t.Helper()
	server := httptest.NewServer(f.handler(t))
	t.Cleanup(server.Close)
	db, err := database.NewDB(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := db.Init(); err != nil {
		t.Fatal(err)
	}
	return NewBidirectionalSyncServiceForProvider(server.URL, "tester", "secret", "freshrss", db), db
}

func localSynced(t *testing.T, db *database.DB) int {
	t.Helper()
	var n int
	if err := db.QueryRow("SELECT COUNT(*) FROM feeds WHERE is_freshrss_source = 1").Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestAddRemoteSubscriptionConfirmsAndRecordsTheServerID(t *testing.T) {
	f := &fakeReader{folders: []string{"Uncategorized", "News"}, onEdit: subscribeOK("")}
	s, db := newRemoteTest(t, f)
	result, err := s.AddRemoteSubscription(context.Background(), RemoteSubscriptionRequest{URL: "https://blog.example/rss", Title: "My blog", Category: "News"})
	if err != nil {
		t.Fatal(err)
	}
	if result.RemoteID != "feed/1" || result.Category != "News" || result.Title != "My blog" || result.LocalFeedID == 0 {
		t.Fatalf("result %+v", result)
	}
	var streamID, category string
	if err := db.QueryRow("SELECT freshrss_stream_id, category FROM feeds WHERE id = ?", result.LocalFeedID).Scan(&streamID, &category); err != nil {
		t.Fatal(err)
	}
	if streamID != "feed/1" || category != "News" {
		t.Fatalf("local feed %q in %q", streamID, category)
	}
}

func TestAddRemoteSubscriptionDoesNotTrustAnOKThatChangedNothing(t *testing.T) {
	f := &fakeReader{folders: []string{"Uncategorized"}, onEdit: func(*http.Request, *fakeReader) (int, string) { return 200, "OK" }}
	s, db := newRemoteTest(t, f)
	_, err := s.AddRemoteSubscription(context.Background(), RemoteSubscriptionRequest{URL: "https://blog.example/rss"})
	if !errors.Is(err, ErrNotConfirmed) {
		t.Fatalf("err = %v, want ErrNotConfirmed", err)
	}
	if localSynced(t, db) != 0 {
		t.Fatal("nothing may be saved locally")
	}
}

func TestRejectedSubscriptionRemovesTheCategoryItCreated(t *testing.T) {
	f := &fakeReader{folders: []string{"Uncategorized", "Kept"}}
	f.onEdit = func(r *http.Request, f *fakeReader) (int, string) {
		// FreshRSS creates the category before it fails to fetch the feed.
		f.addFolder(folderName(r.PostForm.Get("a")))
		return 400, "Bad Request!"
	}
	s, db := newRemoteTest(t, f)
	_, err := s.AddRemoteSubscription(context.Background(), RemoteSubscriptionRequest{URL: "https://down.example/rss", Category: "New one"})
	if !errors.Is(err, ErrServerRejected) {
		t.Fatalf("err = %v, want ErrServerRejected", err)
	}
	if len(f.deleted) != 1 || f.deleted[0] != "New one" {
		t.Fatalf("deleted categories %v, want only the one this request created", f.deleted)
	}
	if localSynced(t, db) != 0 {
		t.Fatal("nothing may be saved locally")
	}

	// A category that existed before is never removed.
	f.deleted = nil
	if _, err := s.AddRemoteSubscription(context.Background(), RemoteSubscriptionRequest{URL: "https://down.example/rss", Category: "Kept"}); !errors.Is(err, ErrServerRejected) {
		t.Fatalf("err = %v", err)
	}
	if len(f.deleted) != 0 {
		t.Fatalf("an existing category was deleted: %v", f.deleted)
	}
}

func TestAddRemoteSubscriptionAcceptsTheAddressTheServerDiscovered(t *testing.T) {
	f := &fakeReader{folders: []string{"Uncategorized"}, onEdit: subscribeOK("https://blog.example/feed.xml")}
	s, _ := newRemoteTest(t, f)
	result, err := s.AddRemoteSubscription(context.Background(), RemoteSubscriptionRequest{URL: "https://blog.example/"})
	if err != nil {
		t.Fatal(err)
	}
	if result.URL != "https://blog.example/feed.xml" {
		t.Fatalf("result %+v", result)
	}
}

func TestAddRemoteSubscriptionRefusesDuplicatesBeforeWriting(t *testing.T) {
	f := &fakeReader{folders: []string{"Uncategorized"}, onEdit: subscribeOK(""),
		subs: []Subscription{{ID: "feed/4", Title: "Blog", URL: "https://Blog.example/rss/"}}}
	s, _ := newRemoteTest(t, f)
	result, err := s.AddRemoteSubscription(context.Background(), RemoteSubscriptionRequest{URL: "http://blog.example/rss"})
	if !errors.Is(err, ErrAlreadySubscribed) || result.ExistingRemoteID != "feed/4" {
		t.Fatalf("err = %v, result %+v", err, result)
	}
	if f.subscribe != 0 {
		t.Fatal("no write may be sent for a duplicate")
	}
}

func TestAddRemoteSubscriptionDoesNotGuessBetweenConcurrentAdditions(t *testing.T) {
	f := &fakeReader{folders: []string{"Uncategorized"}}
	f.onEdit = func(r *http.Request, f *fakeReader) (int, string) {
		// Another client adds two other feeds at the same moment; ours fails silently.
		f.subs = append(f.subs,
			Subscription{ID: "feed/10", Title: "Other A", URL: "https://a.example/rss"},
			Subscription{ID: "feed/11", Title: "Other B", URL: "https://b.example/rss"})
		return 200, "OK"
	}
	s, db := newRemoteTest(t, f)
	if _, err := s.AddRemoteSubscription(context.Background(), RemoteSubscriptionRequest{URL: "https://mine.example/rss"}); !errors.Is(err, ErrNotConfirmed) {
		t.Fatalf("err = %v, want ErrNotConfirmed", err)
	}
	if localSynced(t, db) != 0 {
		t.Fatal("other clients' feeds must not be saved as this subscription")
	}
}

func TestListFoldersLeavesOutLabelsAndStates(t *testing.T) {
	f := &fakeReader{folders: []string{"Uncategorized", "Empty one"}}
	s, _ := newRemoteTest(t, f)
	folders, err := s.ListRemoteFolders(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(folders) != 2 || folders[1].Name != "Empty one" {
		t.Fatalf("folders %+v", folders)
	}
}
