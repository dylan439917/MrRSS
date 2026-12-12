package freshrss

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"MrRSS/internal/database"
	"MrRSS/internal/models"
)

// editLikeFreshRSS applies ac=edit the way FreshRSS does: t renames, a moves
// (creating the category), r alone moves to the default category.
func editLikeFreshRSS(r *http.Request, f *fakeReader) (int, string) {
	if r.PostForm.Get("ac") != "edit" {
		return 400, "Bad Request!"
	}
	id := r.PostForm.Get("s")
	for i := range f.subs {
		if f.subs[i].ID != id {
			continue
		}
		if t := r.PostForm.Get("t"); t != "" {
			f.subs[i].Title = t
		}
		if a := r.PostForm.Get("a"); a != "" {
			name := folderName(a)
			f.addFolder(name)
			f.subs[i].Categories = []Category{{ID: a, Label: name}}
		} else if r.PostForm.Get("r") != "" {
			f.subs[i].Categories = []Category{{ID: folderID(f.defaultCategory()), Label: f.defaultCategory()}}
		}
		return 200, "OK"
	}
	return 400, "Bad Request!"
}

type editFixture struct {
	f      *fakeReader
	s      *BidirectionalSyncService
	db     *database.DB
	feedID int64
}

func newEditFixture(t *testing.T) editFixture {
	t.Helper()
	f := &fakeReader{
		folders: []string{"Uncategorized", "Tech"},
		subs:    []Subscription{{ID: "feed/3", Title: "Blog", URL: "https://blog.example/rss", Categories: []Category{{ID: folderID("Tech"), Label: "Tech"}}}},
		onEdit:  editLikeFreshRSS,
	}
	s, db := newRemoteTest(t, f)
	if _, err := s.createFeedsFromSubscriptions(context.Background(), f.subs); err != nil {
		t.Fatal(err)
	}
	var id int64
	if err := db.QueryRow("SELECT id FROM feeds WHERE freshrss_stream_id = 'feed/3'").Scan(&id); err != nil {
		t.Fatal(err)
	}
	return editFixture{f, s, db, id}
}

func (x editFixture) local(t *testing.T) (title, category string) {
	t.Helper()
	if err := x.db.QueryRow("SELECT title, category FROM feeds WHERE id = ?", x.feedID).Scan(&title, &category); err != nil {
		t.Fatal(err)
	}
	return
}

func (x editFixture) queued(t *testing.T) []database.ReaderFeedEdit {
	t.Helper()
	edits, err := x.db.ListReaderFeedEdits("freshrss", "")
	if err != nil {
		t.Fatal(err)
	}
	return edits
}

func ptr(s string) *string { return &s }

func TestEditFeedRenamesAndMovesOnTheServer(t *testing.T) {
	x := newEditFixture(t)
	out, err := x.s.EditFeed(context.Background(), x.feedID, FeedEditRequest{Title: ptr("Engineering blog"), Category: ptr("Reading")})
	if err != nil {
		t.Fatal(err)
	}
	if out.State != FeedSynced {
		t.Fatalf("outcome %+v", out)
	}
	if x.f.subs[0].Title != "Engineering blog" || subscriptionCategory(x.f.subs[0]) != "Reading" {
		t.Fatalf("server: %+v", x.f.subs[0])
	}
	if title, category := x.local(t); title != "Engineering blog" || category != "Reading" {
		t.Fatalf("local: %q in %q", title, category)
	}
	if len(x.queued(t)) != 0 {
		t.Fatal("an applied edit must leave the queue")
	}

	// Moving to the default category.
	if out, err := x.s.EditFeed(context.Background(), x.feedID, FeedEditRequest{Category: ptr("")}); err != nil || out.State != FeedSynced {
		t.Fatalf("move to default: %+v %v", out, err)
	}
	if subscriptionCategory(x.f.subs[0]) != "Uncategorized" {
		t.Fatalf("server category %q", subscriptionCategory(x.f.subs[0]))
	}
}

func TestEditFeedDoesNotTrustAnOKThatChangedNothing(t *testing.T) {
	x := newEditFixture(t)
	x.f.onEdit = func(*http.Request, *fakeReader) (int, string) { return 200, "OK" }
	out, err := x.s.EditFeed(context.Background(), x.feedID, FeedEditRequest{Title: ptr("New name")})
	if err != nil {
		t.Fatal(err)
	}
	if out.State != FeedFailed || out.Reason != "not_applied" {
		t.Fatalf("outcome %+v", out)
	}
	// The user's change stays visible and queued until retried or discarded.
	if title, _ := x.local(t); title != "New name" {
		t.Fatalf("local title %q", title)
	}
	if q := x.queued(t); len(q) != 1 || q[0].State != database.ReaderOperationFailed {
		t.Fatalf("queue %+v", q)
	}
}

func TestEditFeedWaitsForTheServerAndAppliesOnTheNextSync(t *testing.T) {
	x := newEditFixture(t)
	down := true
	healthy := x.f.onEdit
	x.f.onEdit = func(r *http.Request, f *fakeReader) (int, string) {
		if down {
			return 503, "Service Unavailable"
		}
		return healthy(r, f)
	}
	out, err := x.s.EditFeed(context.Background(), x.feedID, FeedEditRequest{Title: ptr("Offline rename")})
	if err != nil {
		t.Fatal(err)
	}
	if out.State != FeedPending {
		t.Fatalf("a server error must leave the edit pending, got %+v", out)
	}
	// A pull while the edit is pending must not put the old title back.
	if _, err := x.s.createFeedsFromSubscriptions(context.Background(), x.f.subs); err != nil {
		t.Fatal(err)
	}
	if title, _ := x.local(t); title != "Offline rename" {
		t.Fatalf("the pull overwrote the pending title: %q", title)
	}

	down = false
	if err := x.s.client.Login(context.Background()); err != nil {
		t.Fatal(err)
	}
	applied, err := x.s.pushPendingFeedEdits(context.Background())
	if err != nil || applied != 1 {
		t.Fatalf("applied %d, %v", applied, err)
	}
	if x.f.subs[0].Title != "Offline rename" || len(x.queued(t)) != 0 {
		t.Fatalf("server %+v, queue %d", x.f.subs[0], len(x.queued(t)))
	}
}

// conflictFixture leaves an unsent rename "Mine" while the title is changed
// to "Theirs" on the server, then pulls.
func conflictFixture(t *testing.T) editFixture {
	t.Helper()
	x := newEditFixture(t)
	x.f.onEdit = func(*http.Request, *fakeReader) (int, string) { return 503, "" }
	if _, err := x.s.EditFeed(context.Background(), x.feedID, FeedEditRequest{Title: ptr("Mine")}); err != nil {
		t.Fatal(err)
	}
	x.f.subs[0].Title = "Theirs" // changed in the web interface or on another device
	x.pull(t)
	return x
}

func (x editFixture) pull(t *testing.T) {
	t.Helper()
	if _, err := x.s.createFeedsFromSubscriptions(context.Background(), x.f.subs); err != nil {
		t.Fatal(err)
	}
}

func TestAChangeMadeOnTheServerWinsAndIsShownAsAConflict(t *testing.T) {
	x := conflictFixture(t)
	if title, _ := x.local(t); title != "Theirs" {
		t.Fatalf("local title %q, want the server's", title)
	}
	edits := x.queued(t)
	if len(edits) != 1 || edits[0].State != database.ReaderOperationFailed || edits[0].LastError != database.ReaderEditChangedElsewhere {
		t.Fatalf("the conflict must stay visible: %+v", edits)
	}
	// Later syncs neither send it nor show it again.
	x.f.onEdit = editLikeFreshRSS
	if _, err := x.s.pushPendingFeedEdits(context.Background()); err != nil {
		t.Fatal(err)
	}
	x.pull(t)
	if title, _ := x.local(t); title != "Theirs" || x.f.subs[0].Title != "Theirs" {
		t.Fatalf("local %q, server %q: the conflict was resolved without the user", title, x.f.subs[0].Title)
	}
}

func TestRetryingAConflictAppliesTheLocalValue(t *testing.T) {
	x := conflictFixture(t)
	x.f.onEdit = editLikeFreshRSS
	out, err := x.s.RetryFeedEdit(context.Background(), x.feedID)
	if err != nil || out.State != FeedSynced {
		t.Fatalf("outcome %+v %v", out, err)
	}
	if title, _ := x.local(t); title != "Mine" || x.f.subs[0].Title != "Mine" || len(x.queued(t)) != 0 {
		t.Fatalf("local %q, server %q, queue %d", title, x.f.subs[0].Title, len(x.queued(t)))
	}
}

func TestDiscardingAConflictKeepsTheServerValue(t *testing.T) {
	x := conflictFixture(t)
	if err := x.s.DiscardFeedEdit(x.feedID); err != nil {
		t.Fatal(err)
	}
	if title, _ := x.local(t); title != "Theirs" || len(x.queued(t)) != 0 {
		t.Fatalf("local %q, queue %d", title, len(x.queued(t)))
	}
}

func TestAConflictFollowsFurtherServerChanges(t *testing.T) {
	x := conflictFixture(t)
	x.f.subs[0].Title = "Theirs again"
	x.pull(t)
	if title, _ := x.local(t); title != "Theirs again" {
		t.Fatalf("local %q", title)
	}
	if edits := x.queued(t); len(edits) != 1 || edits[0].BaseTitle != "Theirs again" {
		t.Fatalf("base not updated: %+v", edits)
	}
	// The server reaching the local value settles it.
	x.f.subs[0].Title = "Mine"
	x.pull(t)
	if len(x.queued(t)) != 0 {
		t.Fatal("an edit the server now matches must leave the queue")
	}
}

func TestAPendingEditIsKeptWhileTheServerIsUnchanged(t *testing.T) {
	x := newEditFixture(t)
	x.f.onEdit = func(*http.Request, *fakeReader) (int, string) { return 503, "" }
	if _, err := x.s.EditFeed(context.Background(), x.feedID, FeedEditRequest{Title: ptr("Mine")}); err != nil {
		t.Fatal(err)
	}
	x.pull(t)
	if title, _ := x.local(t); title != "Mine" {
		t.Fatalf("local %q: a pull must not undo an unsent edit", title)
	}
	if edits := x.queued(t); len(edits) != 1 || edits[0].State != database.ReaderOperationPending {
		t.Fatalf("queue %+v", edits)
	}
}

func TestDiscardingAnEditRestoresTheServerValues(t *testing.T) {
	x := newEditFixture(t)
	x.f.onEdit = func(*http.Request, *fakeReader) (int, string) { return 400, "Bad Request!" }
	out, err := x.s.EditFeed(context.Background(), x.feedID, FeedEditRequest{Title: ptr("Rejected"), Category: ptr("Elsewhere")})
	if err != nil || out.State != FeedFailed || out.Reason != "rejected" {
		t.Fatalf("outcome %+v %v", out, err)
	}
	if err := x.s.DiscardFeedEdit(x.feedID); err != nil {
		t.Fatal(err)
	}
	if title, category := x.local(t); title != "Blog" || category != "Tech" {
		t.Fatalf("local after discard: %q in %q", title, category)
	}
	if len(x.queued(t)) != 0 {
		t.Fatal("a discarded edit must leave the queue")
	}
}

func TestEditFeedRefusesFeedsOfOtherSources(t *testing.T) {
	x := newEditFixture(t)
	localID, err := x.db.AddFeed(&models.Feed{Title: "Local", URL: "https://local.example/rss"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := x.s.EditFeed(context.Background(), localID, FeedEditRequest{Title: ptr("x")}); !errors.Is(err, ErrNotSyncedFeed) {
		t.Fatalf("err = %v", err)
	}
	if _, err := x.s.EditFeed(context.Background(), x.feedID, FeedEditRequest{Title: ptr("  ")}); err == nil {
		t.Fatal("an empty title must be refused")
	}
}

func TestRemoteCategoryNameRemovesTheLocalSuffix(t *testing.T) {
	for local, remote := range map[string]string{
		"News (FreshRSS)": "News", "News (FreshRSS 2)": "News", "News": "News",
		"News (Miniflux)": "News", "A (FreshRSS x)": "A (FreshRSS x)",
	} {
		if got := remoteCategoryName(local); got != remote {
			t.Errorf("%q -> %q, want %q", local, got, remote)
		}
	}
}

func TestUnreachableServerIsNotReportedAsALoginFailure(t *testing.T) {
	x := newEditFixture(t)
	x.s.client.baseURL = "http://127.0.0.1:9/api/greader.php"
	out, err := x.s.EditFeed(context.Background(), x.feedID, FeedEditRequest{Title: ptr("Offline")})
	if err != nil {
		t.Fatal(err)
	}
	if out.State != FeedPending || out.Reason != "unreachable" {
		t.Fatalf("outcome %+v, want pending/unreachable", out)
	}
}

// A Chinese FreshRSS account names its default category "未分类".
func chineseFixture(t *testing.T) editFixture {
	t.Helper()
	f := &fakeReader{
		defaultName: "未分类",
		folders:     []string{"未分类", "Tech"},
		subs: []Subscription{
			{ID: "feed/3", Title: "Blog", URL: "https://blog.example/rss", Categories: []Category{{ID: folderID("Tech"), Label: "Tech"}}},
			{ID: "feed/4", Title: "Other", URL: "https://other.example/rss", Categories: []Category{{ID: folderID("未分类"), Label: "未分类"}}},
		},
		onEdit: editLikeFreshRSS,
	}
	s, db := newRemoteTest(t, f)
	if _, err := s.createFeedsFromSubscriptions(context.Background(), f.subs); err != nil {
		t.Fatal(err)
	}
	var id int64
	if err := db.QueryRow("SELECT id FROM feeds WHERE freshrss_stream_id = 'feed/3'").Scan(&id); err != nil {
		t.Fatal(err)
	}
	return editFixture{f, s, db, id}
}

func TestMovingToTheDefaultCategoryOfAChineseAccount(t *testing.T) {
	x := chineseFixture(t)
	for _, target := range []string{"", "未分类"} {
		x.f.subs[0].Categories = []Category{{ID: folderID("Tech"), Label: "Tech"}}
		x.pull(t)
		out, err := x.s.EditFeed(context.Background(), x.feedID, FeedEditRequest{Category: ptr(target)})
		if err != nil || out.State != FeedSynced {
			t.Fatalf("move to %q: %+v %v", target, out, err)
		}
		if got := subscriptionCategory(x.f.subs[0]); got != "未分类" {
			t.Fatalf("server category %q", got)
		}
	}
}

func TestTheDefaultCategoryOfAChineseAccountIsProtected(t *testing.T) {
	x := chineseFixture(t)
	ctx := context.Background()
	if _, err := x.s.RenameCategory(ctx, "未分类", "收件箱"); reason(err) != "default_category" {
		t.Fatalf("rename: %v", err)
	}
	if _, err := x.s.DeleteCategory(ctx, "未分类"); reason(err) != "default_category" {
		t.Fatalf("delete: %v", err)
	}
	if _, err := x.s.RenameCategory(ctx, "Tech", "未分类"); reason(err) != "category_exists" {
		t.Fatalf("rename onto the default: %v", err)
	}
	out, err := x.s.DeleteCategory(ctx, "Tech")
	if err != nil || out.Moved != 1 || out.DefaultCategory != "未分类" {
		t.Fatalf("delete Tech: %+v %v", out, err)
	}
}
