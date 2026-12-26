package server

import (
	"context"
	"encoding/json"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/victor141516/Nestrr/internal/availability"
	"github.com/victor141516/Nestrr/internal/config"
	"github.com/victor141516/Nestrr/internal/integrations"
	"github.com/victor141516/Nestrr/internal/store"
)

func TestForceStartNeedsAWaitingDownload(t *testing.T) {
	for state, want := range map[string]int{"stalledDL": 202, "queuedDL": 202, "downloading": 409, "forcedDL": 409, "pausedDL": 409} {
		hashes := []string{"0123456789abcdef0123456789abcdef01234567", "89abcdef0123456789abcdef0123456789abcdef"}
		var started string
		qb := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/api/v2/torrents/info":
				_ = json.NewEncoder(w).Encode([]map[string]any{{"hash": r.URL.Query().Get("hashes"), "state": state}})
			case "/api/v2/torrents/setForceStart":
				started = r.FormValue("hashes")
			}
		}))
		database := newTestStore(t)
		user, _ := database.CreateFirstAdmin(context.Background(), "admin", "hash", "en-US")
		for _, hash := range hashes {
			if err := database.AssociateTorrent(context.Background(), user.ID, "show", 5, hash, "Shows"); err != nil {
				t.Fatal(err)
			}
		}
		s := newTestServer(Options{Store: database, Integrations: integrations.New("", "", qb.URL, "", "", slog.New(slog.DiscardHandler))})
		response := httptest.NewRecorder()
		s.torrentForceStart(response, as(user, httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"MediaType":"tv","TMDBID":5}`))))
		if response.Code != want || (want == 202) != (strings.Count(started, "|") == 1) {
			t.Errorf("%s: %d %s, started %q", state, response.Code, response.Body, started)
		}
		qb.Close()
	}
}

func TestUnavailableTitleShowsItsMostAdvancedDownload(t *testing.T) {
	progress := map[string]float64{
		"0000000000000000000000000000000000000001": .25,
		"0000000000000000000000000000000000000002": .8,
		"0000000000000000000000000000000000000003": .8,
	}
	qb := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hash := r.URL.Query().Get("hashes"); hash != "" {
			_ = json.NewEncoder(w).Encode([]map[string]any{{"hash": hash, "progress": progress[hash]}})
		}
	}))
	defer qb.Close()
	s, _, _ := newAvailabilityTestServer(t)
	s.availability.Torrents = integrations.New("", "", qb.URL, "", "", s.Log)
	user, _ := s.Store.CreateFirstAdmin(context.Background(), "admin", "hash", "en-US")
	for _, hash := range slices.Sorted(maps.Keys(progress)) {
		if err := s.Store.AssociateTorrent(context.Background(), user.ID, "movie", 9, hash, "Movies"); err != nil {
			t.Fatal(err)
		}
	}
	found := s.availability.Resolve(context.Background(), user.ID, availability.Input{Kind: "movie", TMDBID: 9, OriginalTitle: "X", OriginalLanguage: "en"})
	if found.Torrent == nil || found.Torrent.Hash != "0000000000000000000000000000000000000003" { // the latest one of a tie
		t.Fatalf("%#v", found.Torrent)
	}
}

func TestSubmitOnlyUsesTheConfiguredCategories(t *testing.T) {
	s := newTestServer(Options{Config: config.Config{QBittorrentMovieCategory: "Films", QBittorrentShowCategory: "Series"}})
	for category, want := range map[string]int{"": 400, "Other": 400, "Films": 502, "Series": 502} { // there is no qBittorrent
		response := httptest.NewRecorder()
		s.torrentSubmit(response, as(store.User{}, httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"URL":"magnet:?xt=urn:btih:0123456789abcdef0123456789abcdef01234567","Category":"`+category+`"}`))))
		if response.Code != want {
			t.Errorf("category %q: %d %s", category, response.Code, response.Body)
		}
	}
}
