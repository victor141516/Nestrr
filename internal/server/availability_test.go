package server

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/victor141516/Nestrr/internal/availability"
	"github.com/victor141516/Nestrr/internal/config"
	"github.com/victor141516/Nestrr/internal/store"
)

func newAvailabilityTestServer(t *testing.T) (*Server, string, string) {
	t.Helper()
	root := t.TempDir()
	movies := filepath.Join(root, "Movies")
	shows := filepath.Join(root, "Shows")
	if err := os.MkdirAll(movies, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(shows, 0o755); err != nil {
		t.Fatal(err)
	}
	db, err := store.Open(filepath.Join(root, "nestrr.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return newTestServer(Options{
		Config: config.Config{MovieLibraryRoot: movies, ShowLibraryRoot: shows, PlarrHost: "http://plarr.test"},
		Store:  db,
	}), movies, shows
}

func TestResolveAvailabilityUsesEnglishMovieNameInsteadOfLocalizedDisplayName(t *testing.T) {
	s, movies, _ := newAvailabilityTestServer(t)
	canonicalPath := filepath.Join(movies, "Dune - Part Two (2024).mkv")
	if err := os.WriteFile(canonicalPath, []byte("video"), 0o644); err != nil {
		t.Fatal(err)
	}
	s.availability.TMDB = newTestTMDB(t, s.Store, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/movie/693134" || r.URL.Query().Get("language") != "en-US" {
			t.Errorf("unexpected TMDB request: %s?%s", r.URL.Path, r.URL.RawQuery)
			http.Error(w, "unexpected request", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"id":693134,"title":"Dune: Part Two"}`)
	})

	got := s.availability.Resolve(context.Background(), 0, availability.Input{
		Kind:   "movie",
		TMDBID: 693134,
		Title:  "Dune: Parte dos",
		Year:   2024,
	})

	if !got.Available || got.Path != canonicalPath {
		t.Fatalf("availability = %#v; want canonical English path %q", got, canonicalPath)
	}
}

func TestResolveAvailabilityFetchesEnglishShowNameForNonEnglishOriginal(t *testing.T) {
	s, _, shows := newAvailabilityTestServer(t)
	episodePath := filepath.Join(shows, "Money Heist", "Season 1", "Money Heist S01E01.mkv")
	if err := os.MkdirAll(filepath.Dir(episodePath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(episodePath, []byte("video"), 0o644); err != nil {
		t.Fatal(err)
	}

	s.availability.TMDB = newTestTMDB(t, s.Store, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/tv/71446" || r.URL.Query().Get("language") != "en-US" {
			t.Errorf("unexpected TMDB request: %s?%s", r.URL.Path, r.URL.RawQuery)
			http.Error(w, "unexpected request", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"id":71446,"name":"Money Heist"}`)
	})

	got := s.availability.Resolve(context.Background(), 0, availability.Input{
		Kind:             "episode",
		TMDBID:           123,
		Show:             "La casa de papel",
		OriginalShow:     "La casa de papel",
		OriginalLanguage: "es",
		ShowTMDBID:       71446,
		Season:           1,
		Episode:          1,
	})

	if !got.Available || got.Path != episodePath {
		t.Fatalf("availability = %#v; want canonical English path %q", got, episodePath)
	}
}

func TestAvailabilityAnswersInOrder(t *testing.T) {
	s, movies, _ := newAvailabilityTestServer(t)
	if err := os.WriteFile(filepath.Join(movies, "Second (2002).mkv"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	items := `[{"kind":"movie","tmdbId":1,"originalTitle":"First","originalLanguage":"en","year":2001},{"kind":"movie","tmdbId":2,"originalTitle":"Second","originalLanguage":"en-GB","year":2002},{"kind":"game"}]`
	check := func(name string, answer []availability.Output) {
		t.Helper()
		if len(answer) != 3 || answer[0].Available || !answer[1].Available || answer[1].PlayerURL == "" || answer[2].Error == "" {
			t.Errorf("%s: %#v", name, answer)
		}
	}
	response := httptest.NewRecorder()
	s.checkAvailability(response, as(store.User{}, httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"items":`+items+`}`))))
	var checked struct{ Items []availability.Output }
	if err := json.Unmarshal(response.Body.Bytes(), &checked); err != nil {
		t.Fatal(err)
	}
	check("check", checked.Items)

	response = httptest.NewRecorder()
	s.streamAvailability(response, as(store.User{}, httptest.NewRequest(http.MethodGet, "/?items="+base64.RawURLEncoding.EncodeToString([]byte(items)), nil)))
	streamed := []availability.Output{}
	for event := range strings.SplitSeq(strings.TrimSpace(response.Body.String()), "\n\n") {
		var item availability.Output
		if err := json.Unmarshal([]byte(strings.TrimPrefix(event, "event: availability\ndata: ")), &item); err != nil {
			t.Fatalf("event %q: %v", event, err)
		}
		streamed = append(streamed, item)
	}
	check("stream", streamed)

	s.StopStreams()
	response = httptest.NewRecorder()
	s.streamAvailability(response, as(store.User{}, httptest.NewRequest(http.MethodGet, "/?items="+base64.RawURLEncoding.EncodeToString([]byte(items)), nil)))
	if response.Body.Len() != 0 {
		t.Errorf("a stream went on during the shutdown: %s", response.Body)
	}
}

// searchTMDB answers searches and titles as TMDB does for a library that it has
// partly renamed.
func searchTMDB(t *testing.T, searches *atomic.Int32) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		w.Header().Set("Content-Type", "application/json")
		switch key := r.URL.Path + "|" + q.Get("query") + "|" + q.Get("language"); key {
		case "/search/movie|The Moon|en-US":
			_, _ = io.WriteString(w, `{"results":[{"id":1,"title":"Killers of the Flower Moon"},{"id":2,"title":"The Moon","original_title":"Deo mun"}]}`)
		case "/search/movie|The Moon|es-ES":
			_, _ = io.WriteString(w, `{"results":[{"id":1,"title":"Los asesinos de la luna"},{"id":2,"title":"La luna"}]}`)
		case "/search/movie|Ice Skater|en-US":
			_, _ = io.WriteString(w, `{"results":[{"id":3,"title":"The Drift","original_title":"Ice Skater"}]}`)
		case "/search/tv|El Turco|en-US":
			_, _ = io.WriteString(w, `{"results":[{"id":4,"name":"El-Turk","original_name":"El Turco"}]}`)
		case "/search/tv|A Plan|en-US":
			_, _ = io.WriteString(w, `{"results":[{"id":5,"name":"A Planet"},{"id":6,"name":"Another Plan"}]}`)
		case "/movie/3||en-US":
			_, _ = io.WriteString(w, `{"id":3,"title":"The Drift"}`)
		case "/tv/4||en-US":
			_, _ = io.WriteString(w, `{"id":4,"name":"El-Turk"}`)
		default:
			if !strings.HasPrefix(r.URL.Path, "/search/") {
				t.Errorf("unexpected TMDB request: %s", key)
			}
			_, _ = io.WriteString(w, `{"results":[]}`)
		}
		if strings.HasPrefix(r.URL.Path, "/search/") {
			searches.Add(1)
		}
	}
}

func TestLibraryFilesBelongToTheTitleTheyAreNamedAfter(t *testing.T) {
	s, movies, shows := newAvailabilityTestServer(t)
	var searches atomic.Int32
	s.availability.TMDB = newTestTMDB(t, s.Store, searchTMDB(t, &searches))
	for _, path := range []string{
		filepath.Join(movies, "The Moon (2023).mkv"), filepath.Join(movies, "Ice Skater (2026).mkv"),
		filepath.Join(shows, "El Turco", "Season 1", "El Turco S01E01.mkv"), filepath.Join(shows, "A Plan", "Season 1", "A Plan S01E01.mkv"),
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	ctx := context.Background()
	for _, test := range []struct {
		name      string
		in        availability.Input
		available bool
	}{
		{"renamed movie", availability.Input{Kind: "movie", TMDBID: 3, Year: 2026}, true},
		{"renamed show", availability.Input{Kind: "show", TMDBID: 4}, true},
		{"episode of a renamed show", availability.Input{Kind: "episode", TMDBID: 40, ShowTMDBID: 4, Season: 1, Episode: 1}, true},
		{"missing episode", availability.Input{Kind: "episode", TMDBID: 41, ShowTMDBID: 4, Season: 1, Episode: 2}, false},
		{"title with similar words", availability.Input{Kind: "movie", TMDBID: 1, OriginalTitle: "Killers of the Flower Moon", OriginalLanguage: "en", Year: 2023}, false},
		{"doubtful show", availability.Input{Kind: "show", TMDBID: 5, OriginalShow: "A Planet", OriginalLanguage: "en"}, false},
	} {
		if got := s.availability.Resolve(ctx, 0, test.in); got.Available != test.available || got.Error != "" {
			t.Errorf("%s: %#v", test.name, got)
		}
	}
	items, err := s.availability.Library(ctx, "es-ES")
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]int{}
	for _, item := range items {
		ids[item.Title] = item.TMDBID
		if item.Title == "The Moon" && !strings.Contains(string(item.Metadata), "La luna") {
			t.Errorf("not in the language of the user: %s", item.Metadata)
		}
	}
	if want := map[string]int{"The Moon": 2, "Ice Skater": 3, "El Turco": 4, "A Plan": 0}; !maps.Equal(ids, want) {
		t.Fatalf("identified %v, want %v", ids, want)
	}
	asked := searches.Load()
	s.availability.Resolve(ctx, 0, availability.Input{Kind: "movie", TMDBID: 3, Year: 2026})
	if searches.Load() != asked {
		t.Fatal("TMDB was asked again about a known library")
	}
}
