package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/victor141516/Nestrr/internal/ratings"
	"github.com/victor141516/Nestrr/internal/store"
	"github.com/victor141516/Nestrr/internal/tmdb"
)

func route(t *testing.T, path string) Route {
	t.Helper()
	parsed, ok := ParseRoute(path)
	if !ok {
		t.Fatalf("route %q is not supported", path)
	}
	return parsed
}

// testService answers the paths of TMDB with the given documents.
func testService(t *testing.T, documents map[string]string) *Service {
	t.Helper()
	database, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		document, ok := documents[r.URL.Path]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			document = `{"status_code":34}`
		}
		if document == "" {
			w.WriteHeader(http.StatusBadGateway)
		}
		_, _ = io.WriteString(w, document)
	}))
	t.Cleanup(upstream.Close)
	log := slog.New(slog.DiscardHandler)
	return &Service{Store: database, Log: log, TMDB: &tmdb.Client{BaseURL: upstream.URL, TTL: time.Hour, HTTP: upstream.Client(), Store: database, Log: log}}
}

func TestParseRoute(t *testing.T) {
	for path, want := range map[string]Route{
		"movie/550":                {Kind: "movie", ID: 550, Detail: true},
		"tv/1399/credits":          {Kind: "tv", ID: 1399, Resource: "credits"},
		"movie/550/keywords":       {Kind: "movie", ID: 550, Resource: "keywords"},
		"collection/10":            {Kind: "collection", ID: 10, Detail: true},
		"tv/42/season/3":           {Kind: "season", ID: 42003, Detail: true},
		"tv/42/season/3/episode/7": {Kind: "episode", ID: 42003007, Detail: true},
		"search/movie":             {},
		"configuration/countries":  {},
		"certification/movie/list": {},
		"genre/tv/list":            {},
	} {
		want.Path = path
		if got := route(t, path); got != want {
			t.Errorf("%s = %#v", path, got)
		}
	}
	for _, path := range []string{"", "movie", "movie/x", "account/1", "movie/1/images", "../movie/1", "movie/1/"} {
		if _, ok := ParseRoute(path); ok {
			t.Errorf("%q is supported", path)
		}
	}
}

func TestFetchKeepsRicherDocumentsApart(t *testing.T) {
	s := testService(t, map[string]string{"/movie/1": `{"id":1,"title":"Movie"}`})
	ctx := context.Background()
	rich := Request{Route: route(t, "movie/1"), Query: url.Values{"append_to_response": {"release_dates"}}, Language: "es-ES"}
	if answer, err := s.Fetch(ctx, rich); err != nil || answer.Status != 200 {
		t.Fatalf("%#v %v", answer, err)
	}
	if _, err := s.Store.GetMetadata(ctx, "movie", 1, "es-ES"); !errors.Is(err, store.ErrNotFound) {
		t.Fatal("a richer document took the place of the shared one")
	}
	plain := Request{Route: route(t, "movie/1"), Language: "es-ES"}
	for i, stored := range []bool{false, true} {
		if answer, err := s.Fetch(ctx, plain); err != nil || answer.Stored != stored {
			t.Fatalf("request %d: %#v %v", i, answer, err)
		}
	}
}

func TestFetchPassesOnWhatTMDBAnswers(t *testing.T) {
	s := testService(t, nil)
	answer, err := s.Fetch(context.Background(), Request{Route: route(t, "movie/1")})
	if err != nil || answer.Status != http.StatusNotFound || !strings.Contains(string(answer.Body), "34") {
		t.Fatalf("%#v %v", answer, err)
	}
	s.TMDB.BaseURL = "http://127.0.0.1:1"
	if _, err := s.Fetch(context.Background(), Request{Route: route(t, "movie/2")}); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("unreachable TMDB: %v", err)
	}
}

func TestRefreshingAShowRefreshesItsSeasons(t *testing.T) {
	s := testService(t, map[string]string{
		"/tv/5":          `{"id":5,"name":"Show","seasons":[{"season_number":0},{"season_number":1}]}`,
		"/tv/5/season/0": `{"season_number":0}`, "/tv/5/season/1": `{"season_number":1}`,
	})
	if _, err := s.Fetch(context.Background(), Request{Route: route(t, "tv/5"), Refresh: true}); err != nil {
		t.Fatal(err)
	}
	if seasons, err := s.Store.SeasonMetadata(context.Background(), 5); err != nil || len(seasons) != 2 {
		t.Fatalf("seasons = %v, %v", seasons, err)
	}
}

func TestAdjacentEpisode(t *testing.T) {
	documents := map[string]string{
		"/tv/5/season/1": `{"episodes":[{"id":11,"episode_number":1},{"id":12,"episode_number":2}]}`,
		"/tv/5/season/2": `{"episodes":[]}`,
		"/tv/5/season/3": `{"episodes":[{"id":31,"episode_number":1}]}`,
		"/tv/6/season/1": `{"episodes":[{"id":61,"episode_number":1}]}`,
		"/tv/6/season/2": "",
	}
	s := testService(t, documents)
	for _, tc := range []struct{ season, episode, step, id, inSeason int }{
		{1, 1, 1, 12, 1}, {1, 2, -1, 11, 1}, {1, 2, 1, 31, 3}, {3, 1, -1, 12, 1}, {3, 1, 1, 0, 0}, {1, 1, -1, 0, 0},
	} {
		episode, found, err := s.AdjacentEpisode(context.Background(), "en-US", 5, tc.season, tc.episode, tc.step)
		if err != nil || found != (tc.id > 0) || episode.ID != tc.id || episode.SeasonNumber != tc.inSeason {
			t.Errorf("S%dE%d %+d: %#v %v %v", tc.season, tc.episode, tc.step, episode, found, err)
		}
	}
	if _, _, err := s.AdjacentEpisode(context.Background(), "en-US", 6, 1, 1, 1); err == nil {
		t.Error("a failure of TMDB was taken for the end of the show")
	}
}

func TestParseCompleteMediaRejectsListingsAndIndexesFeatures(t *testing.T) {
	if _, err := ParseComplete("movie", 1, []byte(`{"page":1,"results":[{"id":1}]}`)); err == nil {
		t.Fatal("listing payload was accepted as canonical detail")
	}
	payload := []byte(`{"id":1,"title":"Complete","genres":[{"id":12}],"keywords":{"keywords":[{"id":22}]},"production_companies":[{"id":32,"name":"Studio"}],"credits":{"cast":[{"id":42,"name":"Actor","credit_id":"cast","order":0}],"crew":[{"id":52,"name":"Director","credit_id":"crew","job":"Director","department":"Directing"}]}}`)
	parsed, err := ParseComplete("movie", 1, payload)
	if err != nil {
		t.Fatal(err)
	}
	var features store.CatalogFeatures
	if json.Unmarshal(parsed.Catalog.Features, &features) != nil || len(features.Genres) != 1 || len(features.Keywords) != 1 || len(features.Cast) != 1 || len(features.Directors) != 1 || len(features.Companies) != 1 {
		t.Fatalf("incomplete feature extraction: %#v", features)
	}
}

func TestParseMediaCreditsRetainsCastAndExactCrewJobs(t *testing.T) {
	collected, err := parseCredits([]byte(`{
		"cast":[{"id":1,"name":"Actor","character":"Lead","order":0,"credit_id":"cast-1"}],
		"crew":[
			{"id":2,"name":"Director","department":"Directing","job":"Director","credit_id":"crew-2"},
			{"id":3,"name":"Writer","department":"Writing","job":"Screenplay","credit_id":"crew-3"}
		]
	}`))
	if err != nil {
		t.Fatal(err)
	}
	people, credits := collected.people, collected.credits
	if len(people) != 3 || len(credits) != 3 {
		t.Fatalf("people=%d credits=%d", len(people), len(credits))
	}
	if credits[1].CreditKind != "crew" || credits[1].Job != "Director" || credits[2].Job != "Screenplay" {
		t.Fatalf("crew jobs were not preserved: %#v", credits)
	}
}

func TestParseMovieCompanies(t *testing.T) {
	companies, err := parseMovieCompanies([]byte(`{"production_companies":[{"id":1,"name":"Appian Way","logo_path":"/logo.png","origin_country":"US"}]}`))
	if err != nil || len(companies) != 1 || companies[0].Name != "Appian Way" || companies[0].OriginCountry != "US" {
		t.Fatalf("unexpected companies: %#v %v", companies, err)
	}
}

func TestCatalogRatingsAreEnrichedAndCached(t *testing.T) {
	var calls atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		io.WriteString(w, `[{"tmdb_id":42,"ratings":[{"source":"tomatoes","score":88}]}]`)
	}))
	defer upstream.Close()
	database, err := store.Open(filepath.Join(t.TempDir(), "server.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	service := &Service{Ratings: &ratings.Service{
		MDBListBaseURL: upstream.URL,
		MDBListAPIKey:  "key",
		HTTP:           upstream.Client(),
		Store:          database,
	}}
	payload := []byte(`{"page":1,"results":[{"id":42,"title":"Film"}]}`)

	enriched := service.EnrichRatings(context.Background(), route(t, "discover/movie"), payload, false)
	var document struct {
		Results []struct {
			Score int `json:"rotten_tomatoes_score"`
		} `json:"results"`
	}
	if json.Unmarshal(enriched, &document) != nil || document.Results[0].Score != 88 {
		t.Fatalf("catalog response was not enriched: %s", enriched)
	}
	service.EnrichRatings(context.Background(), route(t, "discover/movie"), payload, false)
	if calls.Load() != 1 {
		t.Fatalf("catalog enrichment bypassed the permanent cache: %d", calls.Load())
	}
	service.EnrichRatings(context.Background(), route(t, "discover/movie"), payload, true)
	if calls.Load() != 2 {
		t.Fatalf("forced enrichment did not refresh the provider: %d", calls.Load())
	}
}

func TestSeriesDetailResolvesIMDbIDForOMDbFallback(t *testing.T) {
	tmdbUpstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/tv/7/external_ids" {
			t.Fatalf("unexpected TMDB path: %s", r.URL.Path)
		}
		io.WriteString(w, `{"imdb_id":"tt0000007"}`)
	}))
	defer tmdbUpstream.Close()
	omdbUpstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("i") != "tt0000007" {
			t.Fatalf("unexpected IMDb ID: %s", r.URL.String())
		}
		io.WriteString(w, `{"Response":"True","Ratings":[{"Source":"Rotten Tomatoes","Value":"84%"}]}`)
	}))
	defer omdbUpstream.Close()
	database, err := store.Open(filepath.Join(t.TempDir(), "series.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	client := &tmdb.Client{BaseURL: tmdbUpstream.URL, Token: "token", TTL: time.Hour, HTTP: tmdbUpstream.Client(), Store: database, Log: logger}
	service := &Service{Ratings: &ratings.Service{TMDB: client, OMDbBaseURL: omdbUpstream.URL, OMDbAPIKey: "key", HTTP: omdbUpstream.Client(), Store: database, Log: logger}}
	enriched := service.EnrichRatings(context.Background(), route(t, "tv/7"), []byte(`{"id":7,"name":"Series"}`), false)
	var document map[string]any
	if json.Unmarshal(enriched, &document) != nil || int(document["rotten_tomatoes_score"].(float64)) != 84 {
		t.Fatalf("series detail did not use its external IMDb ID: %s", enriched)
	}
}
