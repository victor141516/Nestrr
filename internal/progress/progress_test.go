package progress

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"sync"
	"testing"

	"github.com/victor141516/Nestrr/internal/catalog"
	"github.com/victor141516/Nestrr/internal/store"
)

func testService(t *testing.T) (*Service, store.User) {
	t.Helper()
	database, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })
	user, err := database.CreateFirstAdmin(context.Background(), "admin", "hash", "en-US")
	if err != nil {
		t.Fatal(err)
	}
	return &Service{Store: database, Catalog: &catalog.Service{Store: database}, Log: slog.New(slog.DiscardHandler)}, user
}

func record(t *testing.T, s *Service, user store.User, e Event) store.Progress {
	t.Helper()
	p, err := s.Record(context.Background(), user, e)
	if err != nil {
		t.Fatal(err)
	}
	stored, err := s.Store.GetProgress(context.Background(), user.ID, e.MediaType, e.TMDBID)
	if err != nil || !reflect.DeepEqual(p, stored) {
		t.Fatalf("returned %#v, stored %#v (%v)", p, stored, err)
	}
	return p
}

func TestPlaybackCountsOnceItQualifies(t *testing.T) {
	s, user := testService(t)
	e := Event{ID: "one", SessionID: "s", MediaType: "movie", TMDBID: 20, Position: 96, Duration: 100, AudioLanguage: "es"}
	if p := record(t, s, user, e); p.Started || p.Watched || p.PositionSeconds != 0 || p.AudioLanguage != "es" {
		t.Fatalf("a first glance counted: %#v", p)
	}
	if items, _ := s.List(context.Background(), user.ID); len(items) != 0 {
		t.Fatalf("a first glance is listed: %#v", items)
	}
	e.ID, e.Position, e.Qualified, e.AudioLanguage = "two", 40, true, ""
	if p := record(t, s, user, e); !p.Started || p.PositionSeconds != 40 || p.ResumeSeconds != 35 || p.AudioLanguage != "es" {
		t.Fatalf("qualified playback was not stored: %#v", p)
	}
	e.ID, e.Position, e.Qualified = "three", 96, false
	finished := record(t, s, user, e)
	if !finished.Watched || finished.WatchedAt == nil {
		t.Fatalf("a finished title is not watched: %#v", finished)
	}
	e.ID, e.Position = "four", 3
	if p := record(t, s, user, e); !p.Watched || *p.WatchedAt != *finished.WatchedAt || p.ResumeSeconds != 0 {
		t.Fatalf("starting again changed that it was watched: %#v", p)
	}
}

func TestEventsAreRecordedOnce(t *testing.T) {
	s, user := testService(t)
	e := Event{ID: "same", SessionID: "s", MediaType: "movie", TMDBID: 1, Position: 50, Duration: 100, Qualified: true}
	record(t, s, user, e)
	other := e
	other.TMDBID = 2
	for _, repeated := range []Event{e, other} {
		if _, err := s.Record(context.Background(), user, repeated); !errors.Is(err, ErrDuplicateEvent) {
			t.Errorf("repeated event for %d: %v", repeated.TMDBID, err)
		}
	}
}

func TestSimultaneousEventsDoNotUndoEachOther(t *testing.T) {
	s, user := testService(t)
	var events sync.WaitGroup
	for i := range 40 {
		events.Go(func() {
			position := 90.0
			if i == 7 {
				position = 97
			}
			if _, err := s.Record(context.Background(), user, Event{ID: strconv.Itoa(i), SessionID: "s", MediaType: "movie", TMDBID: 1, Position: position, Duration: 100, Qualified: true}); err != nil {
				t.Error(err)
			}
		})
	}
	events.Wait()
	if p, err := s.Store.GetProgress(context.Background(), user.ID, "movie", 1); err != nil || !p.Watched {
		t.Fatalf("the end of the movie was lost: %#v %v", p, err)
	}
}

func inList(t *testing.T, s *Service, user store.User, key string, title store.CatalogKey) bool {
	t.Helper()
	memberships, err := s.Store.ListMemberships(context.Background(), user.ID)
	if err != nil {
		t.Fatal(err)
	}
	return slices.ContainsFunc(memberships, func(m store.ListMembership) bool {
		return m.SystemKey == key && m.MediaType == title.MediaType && m.TMDBID == title.TMDBID
	})
}

func TestFinishingAMovieMovesItToWatched(t *testing.T) {
	s, user := testService(t)
	ctx := context.Background()
	movie := store.CatalogKey{MediaType: "movie", TMDBID: 550}
	for _, key := range []string{"watch-later", "favorites"} {
		if err := s.Store.SetSystemListMembership(ctx, user.ID, key, store.MediaListItem{MediaType: "movie", TMDBID: 550, Title: "Fight Club"}, true); err != nil {
			t.Fatal(err)
		}
	}
	record(t, s, user, Event{ID: "end", SessionID: "s", MediaType: "movie", TMDBID: 550, Position: 99, Duration: 100, Qualified: true})
	if !inList(t, s, user, "watched", movie) || !inList(t, s, user, "favorites", movie) || inList(t, s, user, "watch-later", movie) {
		t.Fatal("a finished movie is not where it belongs")
	}
}

func TestShowIsCompleteWithItsReleasedSpecials(t *testing.T) {
	s, user := testService(t)
	ctx := context.Background()
	const show = 77
	title := store.CatalogKey{MediaType: "tv", TMDBID: show}
	for id, document := range map[int]string{
		store.SeasonMetadataID(show, 0): `{"episodes":[{"id":700,"air_date":"2020-01-01"}]}`,
		store.SeasonMetadataID(show, 1): `{"episodes":[{"id":701,"air_date":"2020-01-02"},{"id":702,"air_date":"2999-01-01"}]}`,
	} {
		if err := s.Store.PutMetadata(ctx, "season", id, "en-US", []byte(document)); err != nil {
			t.Fatal(err)
		}
	}
	mark := func(ids ...int) {
		t.Helper()
		episodes := []Episode{}
		for _, id := range ids {
			episodes = append(episodes, Episode{TMDBID: id, ShowTMDBID: show})
		}
		if _, err := s.SetEpisodesWatched(ctx, user, episodes, true); err != nil {
			t.Fatal(err)
		}
	}
	mark(701, 700)
	if inList(t, s, user, "watched", title) {
		t.Fatal("an unknown show was completed")
	}
	if err := s.Store.PutMetadata(ctx, "tv", show, "en-US", []byte(`{"id":77,"name":"Show","seasons":[{"season_number":0},{"season_number":1}]}`)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetEpisodesWatched(ctx, user, []Episode{{TMDBID: 700}}, false); err != nil {
		t.Fatal(err)
	}
	mark(701)
	if inList(t, s, user, "watched", title) {
		t.Fatal("a show was completed without its special")
	}
	mark(700)
	if !inList(t, s, user, "watched", title) {
		t.Fatal("a show was not completed with every released episode")
	}
}

func TestMarkingEpisodes(t *testing.T) {
	s, user := testService(t)
	ctx := context.Background()
	record(t, s, user, Event{ID: "a", SessionID: "s", MediaType: "episode", TMDBID: 1, ShowTMDBID: 42, Season: 3, Episode: 7, Position: 20, Duration: 100, Qualified: true, SubtitlesEnabled: true})
	updated, err := s.SetEpisodesWatched(ctx, user, []Episode{{TMDBID: 1}, {TMDBID: 2, ShowTMDBID: 42, SeasonNumber: 3, EpisodeNumber: 8}}, true)
	if err != nil || len(updated) != 2 {
		t.Fatalf("%#v %v", updated, err)
	}
	if p := updated[0]; !p.Watched || p.PositionSeconds != 100 || p.ShowTMDBID != 42 || p.EpisodeNumber != 7 || !p.SubtitlesEnabled {
		t.Errorf("started episode: %#v", p)
	}
	if p := updated[1]; !p.Watched || !p.Started || p.EpisodeNumber != 8 {
		t.Errorf("new episode: %#v", p)
	}
	updated, err = s.SetEpisodesWatched(ctx, user, []Episode{{TMDBID: 2}, {TMDBID: 3}}, false)
	if err != nil || updated[0].Watched || updated[0].WatchedAt != nil || updated[1].Watched {
		t.Fatalf("unmarked: %#v %v", updated, err)
	}
	if _, err := s.Store.GetProgress(ctx, user.ID, "episode", 3); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("unmarking an episode created its progress: %v", err)
	}
}

func TestOldProgressRecoversItsShow(t *testing.T) {
	s, user := testService(t)
	ctx := context.Background()
	for id := 987; id <= 989; id++ {
		record(t, s, user, Event{ID: strconv.Itoa(id), SessionID: "s", MediaType: "episode", TMDBID: id, Position: 20, Duration: 100, Qualified: true})
	}
	if err := s.Store.PutMetadata(ctx, "season", store.SeasonMetadataID(42, 3), "en-US", []byte(`{"season_number":3,"episodes":[{"id":987,"episode_number":7}]}`)); err != nil {
		t.Fatal(err)
	}
	if err := s.Store.PutMetadata(ctx, "episode", store.EpisodeMetadataID(43, 2, 5), "en-US", []byte(`{"id":988,"season_number":2,"episode_number":5}`)); err != nil {
		t.Fatal(err)
	}
	items, err := s.List(ctx, user.ID)
	if err != nil || len(items) != 3 {
		t.Fatalf("%#v %v", items, err)
	}
	got := map[int]string{}
	for _, p := range items {
		got[p.TMDBID] = fmt.Sprintf("%d/%d/%d", p.ShowTMDBID, p.SeasonNumber, p.EpisodeNumber)
	}
	if want := map[int]string{987: "42/3/7", 988: "43/2/5", 989: "0/0/0"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}
