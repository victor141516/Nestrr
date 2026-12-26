package tmdb

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/victor141516/Nestrr/internal/store"
)

func TestNormalizedRequestCache(t *testing.T) {
	var calls atomic.Int32
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"ok":true}`)
	}))
	defer up.Close()
	s, err := store.Open(filepath.Join(t.TempDir(), "cache.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	c := Client{BaseURL: up.URL, Token: "token", TTL: time.Hour, HTTP: up.Client(), Store: s, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	q1 := url.Values{"language": {"es-ES"}, "page": {"1"}}
	q2 := url.Values{"page": {"1"}, "language": {"es-ES"}}
	for _, q := range []url.Values{q1, q2} {
		if _, err = c.Get(context.Background(), "/movie/1", q, false); err != nil {
			t.Fatal(err)
		}
	}
	if calls.Load() != 1 {
		t.Fatalf("upstream called %d times", calls.Load())
	}
}

func TestExpiredDocumentIsReturnedAndRefreshed(t *testing.T) {
	var calls atomic.Int32
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, calls.Add(1))
	}))
	defer up.Close()
	s, err := store.Open(filepath.Join(t.TempDir(), "cache.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	c := Client{BaseURL: up.URL, HTTP: up.Client(), Store: s, Log: slog.New(slog.DiscardHandler)} // expires at once
	get := func() Response {
		t.Helper()
		answer, err := c.Get(context.Background(), "/movie/1", nil, false)
		if err != nil {
			t.Fatal(err)
		}
		return answer
	}
	if first := get(); string(first.Body) != "1" || first.Stale {
		t.Fatalf("first: %s %v", first.Body, first.Stale)
	}
	if second := get(); string(second.Body) != "1" || !second.Stale {
		t.Fatalf("second: %s %v", second.Body, second.Stale)
	}
	c.background.Wait()
	if third := get(); string(third.Body) != "2" {
		t.Fatalf("it was not refreshed: %s", third.Body)
	}
	c.Close()
	before := calls.Load()
	get()
	c.background.Wait()
	if calls.Load() != before {
		t.Fatal("a refresh began after closing")
	}
}

func TestExpiredLibraryDoesNotFloodTMDB(t *testing.T) {
	var running, most atomic.Int32
	busy := atomic.Bool{}
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if busy.CompareAndSwap(true, false) {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		most.Store(max(most.Load(), running.Add(1)))
		time.Sleep(2 * time.Millisecond)
		running.Add(-1)
		_, _ = io.WriteString(w, "{}")
	}))
	defer up.Close()
	s, err := store.Open(filepath.Join(t.TempDir(), "cache.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	c := Client{BaseURL: up.URL, HTTP: up.Client(), Store: s, Log: slog.New(slog.DiscardHandler)}
	for range 2 { // the second time, everything has expired
		for id := range 60 {
			if _, err := c.Get(context.Background(), fmt.Sprintf("/movie/%d", id), nil, false); err != nil {
				t.Fatal(err)
			}
		}
	}
	busy.Store(true)
	if answer, err := c.Get(context.Background(), "/movie/new", nil, false); err != nil || answer.Status != http.StatusOK {
		t.Fatalf("a busy moment of TMDB reached the user: %d %v", answer.Status, err)
	}
	c.Close()
	if most.Load() > refreshWorkers+1 {
		t.Fatalf("%d requests at once", most.Load())
	}
}
