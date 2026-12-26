package server

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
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
