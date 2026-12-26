package recommendations

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/victor141516/Nestrr/internal/store"
	"github.com/victor141516/Nestrr/internal/tmdb"
)

func recommendationTestStore(t *testing.T) *store.Store {
	t.Helper()
	database, err := store.Open(filepath.Join(t.TempDir(), "recommendations.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	return database
}

func TestRunHydratesCandidatesAndRecommendationsStayLocal(t *testing.T) {
	database := recommendationTestStore(t)
	ctx := context.Background()
	user, _ := database.CreateFirstAdmin(ctx, "admin", "hash", "es-ES")
	if err := database.SetSystemListMembership(ctx, user.ID, "favorites", store.MediaListItem{MediaType: "movie", TMDBID: 1, Title: "Seed"}, true); err != nil {
		t.Fatal(err)
	}

	requestCount := 0
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestCount++
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/movie/1":
			_, _ = w.Write([]byte(completeMovieJSON(1, "Seed", 10)))
		case r.URL.Path == "/movie/2":
			_, _ = w.Write([]byte(completeMovieJSON(2, "Candidate", 10)))
		case r.URL.Path == "/tv/3":
			_, _ = w.Write([]byte(completeShowJSON(3, "Series", 10)))
		case strings.HasPrefix(r.URL.Path, "/discover/movie"):
			_, _ = w.Write([]byte(`{"page":1,"total_pages":3,"results":[{"id":2,"title":"PARTIAL LISTING"}]}`))
		case strings.HasPrefix(r.URL.Path, "/discover/tv"):
			_, _ = w.Write([]byte(`{"page":1,"total_pages":3,"results":[{"id":3,"name":"PARTIAL LISTING"}]}`))
		case strings.HasSuffix(r.URL.Path, "/tv_credits"):
			_, _ = w.Write([]byte(`{"cast":[{"id":3}],"crew":[{"id":3,"job":"Creator"}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer upstream.Close()
	client := &tmdb.Client{BaseURL: upstream.URL, TTL: time.Hour, HTTP: upstream.Client(), Store: database, Log: slog.New(slog.NewTextHandler(os.Stderr, nil))}
	service := New(ctx, database, client, slog.Default())
	status, started, err := service.RunAsync()
	if err != nil || !started || status.State != "running" {
		t.Fatalf("run did not start: %#v %v %v", status, started, err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		status, err = service.Status(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if status.State != "running" {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if status.State != "completed" {
		t.Fatalf("run did not complete: %#v", status)
	}
	if status.CatalogCount != 3 {
		t.Fatalf("expected three fully hydrated documents, got %#v", status)
	}
	media, err := database.CatalogMediaByKey(ctx, store.CatalogKey{MediaType: "movie", TMDBID: 2})
	if err != nil || media.Title != "Candidate" || strings.Contains(string(media.Payload), "PARTIAL") {
		t.Fatalf("listing payload leaked into canonical catalog: %#v %v", media, err)
	}
	beforeRecommendations := requestCount
	if err := database.PutMetadata(ctx, "movie", 2, "es_es", []byte(`{"id":2,"title":"Candidata compartida","overview":"Metadatos compartidos"}`)); err != nil {
		t.Fatal(err)
	}
	recommendations, err := service.Recommend(ctx, user.ID, "es-ES", "movie", 10)
	if err != nil || len(recommendations) != 1 || recommendations[0].ID != 2 {
		t.Fatalf("unexpected recommendations: %#v %v", recommendations, err)
	}
	if recommendations[0].Title != "Candidata compartida" || recommendations[0].Overview != "Metadatos compartidos" {
		t.Fatalf("recommendation was not localized from its complete document: %#v", recommendations[0])
	}
	if requestCount != beforeRecommendations {
		t.Fatal("live recommendation calculation called TMDB")
	}
}

func completeMovieJSON(id int, title string, genre int) string {
	return `{"id":` + jsonNumber(id) + `,"title":"` + title + `","overview":"Overview","poster_path":"/poster.jpg","release_date":"2025-01-01","vote_average":8,"vote_count":1000,"genres":[{"id":` + jsonNumber(genre) + `}],"keywords":{"keywords":[{"id":20}]},"production_companies":[{"id":30,"name":"Studio"}],"credits":{"cast":[{"id":40,"name":"Actor","credit_id":"cast","order":0}],"crew":[{"id":50,"name":"Director","credit_id":"crew","job":"Director"}]},"translations":{"translations":[{"iso_639_1":"es","data":{"title":"` + title + ` ES","overview":"Descripción"}}]}}`
}

func completeShowJSON(id int, title string, genre int) string {
	return `{"id":` + jsonNumber(id) + `,"name":"` + title + `","first_air_date":"2025-01-01","genres":[{"id":` + jsonNumber(genre) + `}],"keywords":{"results":[{"id":20}]},"production_companies":[{"id":30,"name":"Studio"}],"created_by":[{"id":50,"name":"Creator"}],"credits":{"cast":[{"id":40,"name":"Actor","credit_id":"cast","order":0}],"crew":[]}}`
}

func jsonNumber(value int) string {
	encoded, _ := json.Marshal(value)
	return string(encoded)
}

func TestInterruptedRunIsRepeated(t *testing.T) {
	database := recommendationTestStore(t)
	ctx, cancel := context.WithCancel(context.Background())
	user, _ := database.CreateFirstAdmin(ctx, "admin", "hash", "en-US")
	if err := database.SetSystemListMembership(ctx, user.ID, "favorites", store.MediaListItem{MediaType: "movie", TMDBID: 1, Title: "Seed"}, true); err != nil {
		t.Fatal(err)
	}
	asked := make(chan struct{})
	upstream := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		close(asked)
		<-r.Context().Done()
	}))
	defer upstream.Close()
	service := New(ctx, database, &tmdb.Client{BaseURL: upstream.URL, HTTP: upstream.Client(), Store: database, Log: slog.New(slog.DiscardHandler)}, slog.New(slog.DiscardHandler))
	if _, _, err := service.RunAsync(); err != nil {
		t.Fatal(err)
	}
	<-asked
	cancel()
	service.stopped()
	last, err := database.LatestRecommendationRun(context.Background())
	if err != nil || last.State == "running" || !runIsDue(last) {
		t.Fatalf("interrupted run: %#v %v", last, err)
	}
	if _, started, err := service.RunAsync(); started || err == nil {
		t.Fatal("a run began while stopping")
	}
	last.State, last.FinishedAt = "completed", time.Now().UTC().Format(time.RFC3339Nano)
	if runIsDue(last) {
		t.Fatal("a completed run is repeated at once")
	}
}
