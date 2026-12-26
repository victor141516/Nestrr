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
	c.Close()
	if third := get(); string(third.Body) != "2" {
		t.Fatalf("it was not refreshed: %s", third.Body)
	}
	c.Close()
	if calls.Load() != 2 {
		t.Fatalf("a refresh began while closing: %d calls", calls.Load())
	}
}
