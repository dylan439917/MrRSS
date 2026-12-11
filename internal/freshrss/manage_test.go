package freshrss

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"MrRSS/internal/database"
	"MrRSS/internal/models"
)

// unsubscribeLikeFreshRSS removes a subscription for ac=unsubscribe (400 when
// it is not there) and otherwise edits like FreshRSS.
func unsubscribeLikeFreshRSS(r *http.Request, f *fakeReader) (int, string) {
	if r.PostForm.Get("ac") != "unsubscribe" {
		return editLikeFreshRSS(r, f)
	}
	id := r.PostForm.Get("s")
	for _, list := range []*[]Subscription{&f.subs, &f.hidden} {
		for i := range *list {
			if (*list)[i].ID == id {
				*list = append((*list)[:i], (*list)[i+1:]...)
				return 200, "OK"
			}
		}
	}
	return 400, "Bad Request!"
}

func reason(err error) string {
	var manageErr *ManageError
	if errors.As(err, &manageErr) {
		return manageErr.Reason
	}
	return ""
}

func (x editFixture) addArticle(t *testing.T, favorite bool) {
	t.Helper()
	if _, err := x.db.Exec(`INSERT INTO articles (feed_id, title, url, unique_id, is_favorite, published_at) VALUES (?, 'Post', 'https://blog.example/1', 'u1', ?, CURRENT_TIMESTAMP)`, x.feedID, favorite); err != nil {
		t.Fatal(err)
	}
}

func (x editFixture) count(t *testing.T, query string, args ...any) int {
	t.Helper()
	var n int
	if err := x.db.QueryRow(query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func (x editFixture) remoteState(t *testing.T) string {
	t.Helper()
	states, err := x.db.ReaderFeedRemoteStates("freshrss")
	if err != nil {
		t.Fatal(err)
	}
	return states[x.feedID]
}

func TestUnsubscribeRemovesTheLocalCopyOnlyOnceTheServerConfirms(t *testing.T) {
	x := newEditFixture(t)
	x.f.onEdit = unsubscribeLikeFreshRSS
	x.addArticle(t, true)
	if err := x.s.UnsubscribeFeed(context.Background(), x.feedID); err != nil {
		t.Fatal(err)
	}
	if len(x.f.subs) != 0 {
		t.Fatalf("still subscribed on the server: %+v", x.f.subs)
	}
	if n := x.count(t, "SELECT COUNT(*) FROM feeds WHERE id = ?", x.feedID); n != 0 {
		t.Fatal("the local copy was kept")
	}
	if n := x.count(t, "SELECT COUNT(*) FROM articles WHERE feed_id = ?", x.feedID); n != 0 {
		t.Fatal("the local articles were kept")
	}
}

func TestUnsubscribeKeepsEverythingWhenTheServerDoesNotConfirm(t *testing.T) {
	for name, edit := range map[string]func(*http.Request, *fakeReader) (int, string){
		"unreachable":   func(*http.Request, *fakeReader) (int, string) { return 503, "" },
		"ignored OK":    func(*http.Request, *fakeReader) (int, string) { return 200, "OK" },
		"refused (400)": func(*http.Request, *fakeReader) (int, string) { return 400, "Bad Request!" },
	} {
		t.Run(name, func(t *testing.T) {
			x := newEditFixture(t)
			x.f.onEdit = edit
			x.addArticle(t, true)
			err := x.s.UnsubscribeFeed(context.Background(), x.feedID)
			want := map[string]string{"unreachable": "unreachable", "ignored OK": "not_applied", "refused (400)": "rejected"}[name]
			if reason(err) != want {
				t.Fatalf("reason %q (%v), want %q", reason(err), err, want)
			}
			if n := x.count(t, "SELECT COUNT(*) FROM articles WHERE feed_id = ?", x.feedID); n != 1 {
				t.Fatal("articles were deleted although the server kept the subscription")
			}
		})
	}
}

func TestUnsubscribeAcceptsASubscriptionAlreadyRemovedElsewhere(t *testing.T) {
	x := newEditFixture(t)
	x.f.onEdit = unsubscribeLikeFreshRSS
	x.f.subs = nil // removed on another device; FreshRSS answers 400
	if err := x.s.UnsubscribeFeed(context.Background(), x.feedID); err != nil {
		t.Fatal(err)
	}
	if n := x.count(t, "SELECT COUNT(*) FROM feeds WHERE id = ?", x.feedID); n != 0 {
		t.Fatal("the local copy was kept")
	}
}

func TestUnsubscribeDoesNotTreatAHiddenFeedAsGone(t *testing.T) {
	x := newEditFixture(t)
	x.f.onEdit = func(*http.Request, *fakeReader) (int, string) { return 400, "Bad Request!" }
	x.f.hidden, x.f.subs = x.f.subs, nil
	if reason(x.s.UnsubscribeFeed(context.Background(), x.feedID)) != "rejected" {
		t.Fatal("a hidden subscription was taken for an unsubscribed one")
	}
	if n := x.count(t, "SELECT COUNT(*) FROM feeds WHERE id = ?", x.feedID); n != 1 {
		t.Fatal("the local copy was deleted")
	}
}

func TestUnsubscribeRefusesLocalFeeds(t *testing.T) {
	x := newEditFixture(t)
	id, err := x.db.AddFeed(&models.Feed{Title: "Local", URL: "https://local.example/rss"})
	if err != nil {
		t.Fatal(err)
	}
	if reason(x.s.UnsubscribeFeed(context.Background(), id)) != "not_synced" {
		t.Fatal("a local feed was sent to the server")
	}
}

func TestPullMarksMissingFeedsWithoutDeletingThem(t *testing.T) {
	x := newEditFixture(t)
	x.addArticle(t, true)
	sub := x.f.subs[0]
	ctx := context.Background()
	if err := x.s.client.Login(ctx); err != nil {
		t.Fatal(err)
	}

	// Hidden on the server: missing from the list, still in the export.
	x.f.hidden, x.f.subs = []Subscription{sub}, []Subscription{{ID: "feed/9", URL: "https://other.example/rss"}}
	if err := x.s.reconcileRemoteStates(ctx, x.f.subs); err != nil {
		t.Fatal(err)
	}
	if got := x.remoteState(t); got != database.ReaderFeedHidden {
		t.Fatalf("state %q, want hidden", got)
	}

	// The export fails: nothing is decided.
	x.f.hidden, x.f.exportStatus = nil, 500
	if err := x.s.reconcileRemoteStates(ctx, x.f.subs); err == nil {
		t.Fatal("a failed export was ignored")
	}
	if got := x.remoteState(t); got != database.ReaderFeedHidden {
		t.Fatalf("state %q after a failed export", got)
	}

	// An empty list is not trusted.
	x.f.exportStatus = 0
	if err := x.s.reconcileRemoteStates(ctx, nil); err != nil {
		t.Fatal(err)
	}
	if got := x.remoteState(t); got != database.ReaderFeedHidden {
		t.Fatalf("state %q after an empty list", got)
	}

	// Gone from both: removed, articles and favorites kept.
	if err := x.s.reconcileRemoteStates(ctx, x.f.subs); err != nil {
		t.Fatal(err)
	}
	if got := x.remoteState(t); got != database.ReaderFeedRemoved {
		t.Fatalf("state %q, want removed", got)
	}
	if n := x.count(t, "SELECT COUNT(*) FROM articles WHERE feed_id = ? AND is_favorite = 1", x.feedID); n != 1 {
		t.Fatal("the favorite was lost")
	}

	// Subscribed again: unmarked.
	x.f.subs = append(x.f.subs, sub)
	if err := x.s.reconcileRemoteStates(ctx, x.f.subs); err != nil {
		t.Fatal(err)
	}
	if got := x.remoteState(t); got != "" {
		t.Fatalf("state %q after the feed came back", got)
	}
}

func TestRenameCategoryOnTheServer(t *testing.T) {
	x := newEditFixture(t)
	ctx := context.Background()
	// An unsent move of another feed into the category follows the rename.
	x.f.onEdit = func(*http.Request, *fakeReader) (int, string) { return 503, "" }
	other := "https://two.example/rss"
	x.f.subs = append(x.f.subs, Subscription{ID: "feed/4", Title: "Two", URL: other, Categories: []Category{{ID: folderID("Uncategorized"), Label: "Uncategorized"}}})
	if _, err := x.s.createFeedsFromSubscriptions(ctx, x.f.subs); err != nil {
		t.Fatal(err)
	}
	var twoID int64
	if err := x.db.QueryRow("SELECT id FROM feeds WHERE freshrss_stream_id = 'feed/4'").Scan(&twoID); err != nil {
		t.Fatal(err)
	}
	tech := "Tech"
	if _, err := x.s.EditFeed(ctx, twoID, FeedEditRequest{Category: &tech}); err != nil {
		t.Fatal(err)
	}

	outcome, err := x.s.RenameCategory(ctx, "Tech", "Engineering")
	if err != nil {
		t.Fatal(err)
	}
	if outcome.Category != "Engineering" {
		t.Fatalf("outcome %+v", outcome)
	}
	if _, category := x.local(t); category != "Engineering" {
		t.Fatalf("local category %q", category)
	}
	edits := x.queued(t)
	if len(edits) != 1 || edits[0].Category != "Engineering" {
		t.Fatalf("queued edit not updated: %+v", edits)
	}
}

func TestRenameCategoryRefusals(t *testing.T) {
	ctx := context.Background()
	t.Run("name taken", func(t *testing.T) {
		x := newEditFixture(t)
		x.f.addFolder("News")
		if got := reason(func() error { _, err := x.s.RenameCategory(ctx, "Tech", "news"); return err }()); got != "category_exists" {
			t.Fatalf("reason %q", got)
		}
	})
	t.Run("default category", func(t *testing.T) {
		x := newEditFixture(t)
		x.f.subs[0].Categories = []Category{{ID: folderID("Uncategorized"), Label: "Uncategorized"}}
		if _, err := x.s.createFeedsFromSubscriptions(ctx, x.f.subs); err != nil {
			t.Fatal(err)
		}
		_, err := x.s.RenameCategory(ctx, "Uncategorized", "Other")
		if reason(err) != "default_category" {
			t.Fatalf("reason %q", reason(err))
		}
		_, err = x.s.DeleteCategory(ctx, "Uncategorized")
		if reason(err) != "default_category" {
			t.Fatalf("delete reason %q", reason(err))
		}
	})
	t.Run("another account's feeds", func(t *testing.T) {
		x := newEditFixture(t)
		if _, err := x.db.AddFeed(&models.Feed{Title: "Local", URL: "https://local.example/rss", Category: "Tech (FreshRSS)"}); err != nil {
			t.Fatal(err)
		}
		if _, err := x.db.Exec("UPDATE feeds SET category = 'Tech (FreshRSS)' WHERE id = ?", x.feedID); err != nil {
			t.Fatal(err)
		}
		if got := reason(func() error { _, err := x.s.RenameCategory(ctx, "Tech (FreshRSS)", "X"); return err }()); got != "mixed_category" {
			t.Fatalf("reason %q", got)
		}
	})
}

func TestRenameCategoryShownWithASuffix(t *testing.T) {
	x := newEditFixture(t)
	ctx := context.Background()
	// A local category of the same name makes the synced one "Tech (FreshRSS)".
	if _, err := x.db.AddFeed(&models.Feed{Title: "Local", URL: "https://local.example/rss", Category: "Tech"}); err != nil {
		t.Fatal(err)
	}
	if _, err := x.db.Exec("UPDATE feeds SET category = 'Tech (FreshRSS)' WHERE id = ?", x.feedID); err != nil {
		t.Fatal(err)
	}
	outcome, err := x.s.RenameCategory(ctx, "Tech (FreshRSS)", "Engineering")
	if err != nil {
		t.Fatal(err)
	}
	if subscriptionCategory(x.f.subs[0]) != "Engineering" || outcome.Category != "Engineering" {
		t.Fatalf("server %q, outcome %+v", subscriptionCategory(x.f.subs[0]), outcome)
	}
}

func TestDeleteCategoryMovesItsFeedsToTheDefaultCategory(t *testing.T) {
	x := newEditFixture(t)
	x.addArticle(t, true)
	outcome, err := x.s.DeleteCategory(context.Background(), "Tech")
	if err != nil {
		t.Fatal(err)
	}
	if outcome.Moved != 1 {
		t.Fatalf("outcome %+v", outcome)
	}
	for _, folder := range x.f.folders {
		if folder == "Tech" {
			t.Fatal("the category is still on the server")
		}
	}
	if _, category := x.local(t); category != "Uncategorized" {
		t.Fatalf("local category %q", category)
	}
	if n := x.count(t, "SELECT COUNT(*) FROM articles WHERE feed_id = ?", x.feedID); n != 1 {
		t.Fatal("articles were lost")
	}
}

func TestAFeedRemovedOnTheServerDropsItsUnsentEdit(t *testing.T) {
	x := newEditFixture(t)
	ctx := context.Background()
	x.f.onEdit = func(*http.Request, *fakeReader) (int, string) { return 503, "" }
	if _, err := x.s.EditFeed(ctx, x.feedID, FeedEditRequest{Title: ptr("Mine")}); err != nil {
		t.Fatal(err)
	}
	if err := x.s.client.Login(ctx); err != nil {
		t.Fatal(err)
	}
	x.f.subs = []Subscription{{ID: "feed/9", URL: "https://other.example/rss"}}
	if err := x.s.reconcileRemoteStates(ctx, x.f.subs); err != nil {
		t.Fatal(err)
	}
	if x.remoteState(t) != database.ReaderFeedRemoved || len(x.queued(t)) != 0 {
		t.Fatalf("state %q, queue %+v", x.remoteState(t), x.queued(t))
	}
}
