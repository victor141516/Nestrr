package server

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/victor141516/Nestrr/internal/auth"
	"github.com/victor141516/Nestrr/internal/integrations"
	"github.com/victor141516/Nestrr/internal/store"
	"github.com/victor141516/Nestrr/internal/tmdb"
)

// newTestServer fills in what a test does not care about.
func newTestServer(o Options) *Server {
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	if o.HTTP == nil {
		o.HTTP = http.DefaultClient
	}
	if o.Integrations == nil {
		o.Integrations = integrations.New("", "", "", "", "", o.Log)
	}
	return New(o)
}

func newTestStore(t *testing.T) *store.Store {
	t.Helper()
	database, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })
	return database
}

func newTestTMDB(t *testing.T, database *store.Store, handler http.HandlerFunc) *tmdb.Client {
	t.Helper()
	upstream := httptest.NewServer(handler)
	t.Cleanup(upstream.Close)
	return &tmdb.Client{BaseURL: upstream.URL, Token: "token", TTL: time.Hour, HTTP: upstream.Client(), Store: database, Log: slog.New(slog.DiscardHandler)}
}

// as makes a request on behalf of a user, with alternating names and values of
// path parameters.
func as(user store.User, r *http.Request, params ...string) *http.Request {
	route := chi.NewRouteContext()
	for i := 0; i < len(params); i += 2 {
		route.URLParams.Add(params[i], params[i+1])
	}
	r = r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, route))
	return withSession(r, session{Claims: auth.Claims{UserID: user.ID, IsAdmin: user.IsAdmin}, User: user})
}
