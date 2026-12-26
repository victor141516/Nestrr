package store

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"testing"
	"time"
)

func testStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}
func TestSingleAdministratorBootstrap(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	u, err := s.CreateFirstAdmin(ctx, "admin", "hash", "es-ES")
	if err != nil || !u.IsAdmin {
		t.Fatalf("bootstrap: %v %#v", err, u)
	}
	if _, err = s.CreateFirstAdmin(ctx, "other", "hash", "en-US"); err == nil {
		t.Fatal("second administrator was accepted")
	}
}

func TestUserPreferencesPersistAccentColor(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	u, err := s.CreateFirstAdmin(ctx, "admin", "hash", "es-ES")
	if err != nil {
		t.Fatal(err)
	}
	if u.AccentColor != "#ff624f" {
		t.Fatalf("unexpected default accent: %q", u.AccentColor)
	}
	u, err = s.SetPreferences(ctx, u.ID, "en-US", "#38bdf8")
	if err != nil {
		t.Fatal(err)
	}
	if u.Language != "en-US" || u.AccentColor != "#38bdf8" {
		t.Fatalf("preferences were not persisted: %#v", u)
	}
}
func TestMediaListsArePerUserAndSystemListsCannotBeDeleted(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	admin, _ := s.CreateFirstAdmin(ctx, "admin", "hash", "en-US")
	member, _ := s.CreateUser(ctx, admin.ID, "member", "hash", "en-US")
	lists, err := s.MediaLists(ctx, member.ID)
	if err != nil || len(lists) != 3 {
		t.Fatalf("default lists: %#v %v", lists, err)
	}
	watched, _ := s.SystemMediaList(ctx, member.ID, "watched")
	item := MediaListItem{MediaType: "movie", TMDBID: 42, Title: "A Movie"}
	if _, _, err := s.AddMediaListItem(ctx, member.ID, watched.ID, item); err != nil {
		t.Fatal(err)
	}
	memberships, _ := s.ListMemberships(ctx, member.ID)
	if len(memberships) != 1 || memberships[0].SystemKey != "watched" {
		t.Fatalf("unexpected memberships: %#v", memberships)
	}
	adminMemberships, _ := s.ListMemberships(ctx, admin.ID)
	if len(adminMemberships) != 0 {
		t.Fatalf("member list leaked to administrator: %#v", adminMemberships)
	}
	if err := s.DeleteMediaList(ctx, member.ID, watched.ID); err == nil {
		t.Fatal("system list was deletable")
	}
}

func TestMediaListItemRestoreKeepsOriginalDateAndOverview(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	u, _ := s.CreateFirstAdmin(ctx, "admin", "hash", "en-US")
	list, _ := s.SystemMediaList(ctx, u.ID, "favorites")
	addedAt := "2025-03-14T09:26:53.123456789Z"
	item := MediaListItem{
		MediaType: "movie",
		TMDBID:    550,
		Title:     "Fight Club",
		Overview:  "An insomniac meets a soap maker.",
		AddedAt:   addedAt,
	}
	if _, _, err := s.AddMediaListItem(ctx, u.ID, list.ID, item); err != nil {
		t.Fatal(err)
	}
	if err := s.RemoveMediaListItem(ctx, u.ID, list.ID, "movie", 550); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.AddMediaListItem(ctx, u.ID, list.ID, item); err != nil {
		t.Fatal(err)
	}
	items, err := s.MediaListItems(ctx, u.ID, list.ID, "", "addedAt", "desc")
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].AddedAt != addedAt || items[0].Overview != item.Overview {
		t.Fatalf("restored item lost its snapshot: %#v", items)
	}
}

func TestTorrentAssociationsSupportLegacyTVKind(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	u, _ := s.CreateFirstAdmin(ctx, "admin", "hash", "en-US")
	if err := s.AssociateTorrent(ctx, u.ID, "tv", 42, "0123456789abcdef0123456789abcdef01234567", "Shows"); err != nil {
		t.Fatal(err)
	}
	associations, err := s.TorrentAssociations(ctx, u.ID, "show", 42)
	if err != nil || len(associations) != 1 {
		t.Fatalf("legacy association was not found: %#v %v", associations, err)
	}
	if association := associations[0]; association.InfoHash != "0123456789abcdef0123456789abcdef01234567" || association.Category != "Shows" {
		t.Fatalf("unexpected association: %#v", association)
	}
}

func TestTorrentAssociationsReturnsEveryAssociatedTorrent(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	u, _ := s.CreateFirstAdmin(ctx, "admin", "hash", "en-US")
	hashes := []string{
		"0123456789abcdef0123456789abcdef01234567",
		"89abcdef0123456789abcdef0123456789abcdef",
	}
	for _, hash := range hashes {
		if err := s.AssociateTorrent(ctx, u.ID, "movie", 99, hash, "Movies"); err != nil {
			t.Fatal(err)
		}
	}
	associations, err := s.TorrentAssociations(ctx, u.ID, "movie", 99)
	if err != nil {
		t.Fatal(err)
	}
	if len(associations) != 2 {
		t.Fatalf("got %d associations, want 2: %#v", len(associations), associations)
	}
	got := map[string]bool{}
	for _, association := range associations {
		got[association.InfoHash] = true
	}
	for _, hash := range hashes {
		if !got[hash] {
			t.Fatalf("association %s is missing: %#v", hash, associations)
		}
	}
}

func TestWaitingToWriteCanBeCancelled(t *testing.T) {
	s := testStore(t)
	tx, err := s.beginWrite(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	if err := s.PutMetadata(ctx, "movie", 1, "en-US", []byte(`{}`)); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("a cancelled writer returned %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	_ = tx.Rollback() // as deferred by every caller
	if err := s.PutMetadata(context.Background(), "movie", 1, "en-US", []byte(`{}`)); err != nil {
		t.Fatalf("the turn to write was lost: %v", err)
	}
	if len(s.writing) != 0 {
		t.Fatal("the turn to write was given back twice or never")
	}
}

func TestErrorsTellConflictsFromMissingRows(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	admin, _ := s.CreateFirstAdmin(ctx, "admin", "hash", "en-US")
	if _, err := s.CreateUser(ctx, admin.ID, "ADMIN", "hash", "en-US"); !errors.Is(err, ErrConflict) {
		t.Errorf("repeated username: %v", err)
	}
	if err := s.ResetPassword(ctx, admin.ID, 99, "hash"); !errors.Is(err, ErrNotFound) {
		t.Errorf("password of nobody: %v", err)
	}
	list, _ := s.CreateMediaList(ctx, admin.ID, "Mine")
	other, _ := s.CreateMediaList(ctx, admin.ID, "Other")
	if _, err := s.RenameMediaList(ctx, admin.ID, other.ID, "mine"); !errors.Is(err, ErrConflict) {
		t.Errorf("repeated list name: %v", err)
	}
	if _, err := s.RenameMediaList(ctx, admin.ID+1, list.ID, "Stolen"); !errors.Is(err, ErrNotFound) {
		t.Errorf("list of another user: %v", err)
	}
}

func TestListItemsAreSortedByWhatWasStored(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	user, _ := s.CreateFirstAdmin(ctx, "admin", "hash", "en-US")
	list, _ := s.CreateMediaList(ctx, user.ID, "Mine")
	for _, item := range []MediaListItem{
		{MediaType: "movie", TMDBID: 1, Title: "beta", VoteAverage: 9.9, VoteCount: 3, AddedAt: "2026-01-01T00:00:00Z"},
		{MediaType: "movie", TMDBID: 2, Title: "Alpha", VoteAverage: 7, VoteCount: 500, AddedAt: "2026-01-02T00:00:00Z"},
		{MediaType: "tv", TMDBID: 3, Title: "gamma", VoteAverage: 8, VoteCount: 500, AddedAt: "2026-01-03T00:00:00Z"},
	} {
		if _, _, err := s.AddMediaListItem(ctx, user.ID, list.ID, item); err != nil {
			t.Fatal(err)
		}
	}
	for sort, want := range map[string]string{"": "[3 2 1]", "title": "[3 1 2]", "rating": "[3 2 1]"} {
		items, err := s.MediaListItems(ctx, user.ID, list.ID, "", sort, "desc")
		ids := []int{}
		for _, item := range items {
			ids = append(ids, item.TMDBID)
		}
		if got := fmt.Sprint(ids); err != nil || got != want {
			t.Errorf("sorted by %q: %s, want %s (%v)", sort, got, want, err)
		}
	}
}

func TestShowCreditsKeepItsCreators(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	show := CatalogKey{MediaType: "tv", TMDBID: 5}
	creator, actor := Person{TMDBID: 1, Name: "Creator"}, Person{TMDBID: 2, Name: "Actor"}
	err := s.PutCompleteMedia(ctx, CompleteMedia{
		Catalog: CatalogMedia{CatalogKey: show, Payload: []byte(`{}`), Features: []byte(`{}`), Title: "Show"},
		People:  []Person{creator}, Credits: []MediaCredit{{CreditKey: CreatorCreditKey(1), PersonTMDBID: 1, CreditKind: "crew", Job: "Creator"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := s.ReplaceMediaCredits(ctx, show, []Person{actor}, []MediaCredit{{CreditKey: "a", PersonTMDBID: 2, CreditKind: "cast"}}); err != nil {
			t.Fatal(err)
		}
	}
	features, err := s.CatalogFeaturesForKeys(ctx, []CatalogKey{show})
	if got := features[show]; err != nil || len(got.Directors) != 1 || len(got.Cast) != 1 {
		t.Fatalf("features = %#v, %v", got, err)
	}
}

func TestPruningKeepsUsableSessions(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	user, _ := s.CreateFirstAdmin(ctx, "admin", "hash", "en-US")
	for name, expires := range map[string]time.Duration{"live": time.Hour, "just-expired": -time.Hour, "old": -240 * time.Hour} {
		if err := s.SaveRefresh(ctx, RefreshSession{ID: name, TokenHash: name, UserID: user.ID, ExpiresAt: timestamp(time.Now().Add(expires))}); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.PruneRefreshSessions(ctx, time.Now().Add(-7*24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	for name, kept := range map[string]bool{"live": true, "just-expired": true, "old": false} {
		if _, err := s.RefreshByHash(ctx, name); (err == nil) != kept {
			t.Errorf("%s: %v", name, err)
		}
	}
}
