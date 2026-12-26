package server

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/victor141516/Nestrr/internal/store"
)

func peopleTestServer(t *testing.T, upstream http.Handler) (*Server, *store.Store, store.User) {
	t.Helper()
	database, err := store.Open(filepath.Join(t.TempDir(), "people.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })
	user, err := database.CreateFirstAdmin(context.Background(), "admin", "hash", "es-ES")
	if err != nil {
		t.Fatal(err)
	}
	return newTestServer(Options{Store: database, TMDB: newTestTMDB(t, database, upstream.ServeHTTP)}), database, user
}

func TestPeopleSearchCachesRemoteResultsForTheSpecializedQuery(t *testing.T) {
	var calls atomic.Int32
	service, _, user := peopleTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Path != "/search/person" || r.URL.Query().Get("query") != "margot" || r.URL.Query().Get("language") != "es-ES" {
			t.Fatalf("unexpected request: %s", r.URL.String())
		}
		_, _ = io.WriteString(w, `{"results":[{"id":234352,"name":"Margot Robbie","known_for_department":"Acting","popularity":75},{"id":9,"name":"Hidden","adult":true}]}`)
	}))

	for range 2 {
		response := httptest.NewRecorder()
		service.peopleSearch(response, as(user, httptest.NewRequest(http.MethodGet, "/api/v1/people/search?q=margot&phase=remote", nil)))
		if response.Code != http.StatusOK {
			t.Fatalf("search returned %d: %s", response.Code, response.Body.String())
		}
		var payload struct {
			Results []store.Person `json:"results"`
		}
		if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil || len(payload.Results) != 1 || payload.Results[0].TMDBID != 234352 {
			t.Fatalf("unexpected response: %s", response.Body.String())
		}
	}
	if calls.Load() != 1 {
		t.Fatalf("TMDB calls = %d, want 1", calls.Load())
	}
}

func TestDiscoverMoviesByPeopleOnlyReturnsExactDirectorCredits(t *testing.T) {
	service, _, user := peopleTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/person/10/movie_credits":
			_, _ = io.WriteString(w, `{"crew":[{"id":100,"job":"Director"},{"id":200,"job":"Producer"}]}`)
		case "/discover/movie":
			if r.URL.Query().Get("with_crew") != "10" || r.URL.Query().Get("with_cast") != "20" {
				t.Fatalf("people filters were not forwarded: %s", r.URL.String())
			}
			_, _ = io.WriteString(w, `{"page":1,"total_pages":1,"total_results":2,"results":[{"id":100,"title":"Directed"},{"id":200,"title":"Only produced"}]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	response := httptest.NewRecorder()
	service.discoverMoviesByPeople(response, as(user, httptest.NewRequest(http.MethodGet, "/api/v1/people/discover/movie?directors=10&with_cast=20&page=1", nil)))
	if response.Code != http.StatusOK {
		t.Fatalf("discover returned %d: %s", response.Code, response.Body.String())
	}
	var payload struct {
		Results []struct {
			ID int `json:"id"`
		} `json:"results"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil || len(payload.Results) != 1 || payload.Results[0].ID != 100 {
		t.Fatalf("director filtering was not exact: %s", response.Body.String())
	}
}
