// Package server is the HTTP interface: it reads requests, asks the service in
// charge and writes what it answers.
package server

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/victor141516/Nestrr/internal/auth"
	"github.com/victor141516/Nestrr/internal/availability"
	"github.com/victor141516/Nestrr/internal/catalog"
	"github.com/victor141516/Nestrr/internal/config"
	"github.com/victor141516/Nestrr/internal/images"
	"github.com/victor141516/Nestrr/internal/integrations"
	"github.com/victor141516/Nestrr/internal/keywords"
	"github.com/victor141516/Nestrr/internal/lists"
	"github.com/victor141516/Nestrr/internal/media"
	"github.com/victor141516/Nestrr/internal/plarr"
	"github.com/victor141516/Nestrr/internal/progress"
	"github.com/victor141516/Nestrr/internal/ratings"
	"github.com/victor141516/Nestrr/internal/recommendations"
	"github.com/victor141516/Nestrr/internal/store"
	"github.com/victor141516/Nestrr/internal/tmdb"
)

// Options is what the server needs from outside. The services that depend on
// nothing else are built here.
type Options struct {
	Config          config.Config
	Store           *store.Store
	Auth            *auth.Manager
	TMDB            *tmdb.Client
	Ratings         *ratings.Service
	Recommendations *recommendations.Service
	Keywords        *keywords.Catalog
	Integrations    *integrations.Manager
	Log             *slog.Logger
	HTTP            *http.Client
}

type Server struct {
	Options
	catalog      *catalog.Service
	availability *availability.Resolver
	progress     *progress.Service
	lists        *lists.Service
	images       *images.Cache
	plarr        *plarr.Client

	streaming   context.Context
	stopStreams context.CancelFunc
}

func New(o Options) *Server {
	s := &Server{Options: o}
	s.catalog = &catalog.Service{Store: o.Store, TMDB: o.TMDB, Ratings: o.Ratings, Log: o.Log}
	s.plarr = &plarr.Client{PublicHost: o.Config.PlarrHost, InternalHost: o.Config.PlarrInternalHost, APIKey: o.Config.PlarrAPIKey, HTTP: o.HTTP}
	s.availability = &availability.Resolver{
		Media: media.Resolver{MoviesRoot: o.Config.MovieLibraryRoot, ShowsRoot: o.Config.ShowLibraryRoot},
		TMDB:  o.TMDB, Store: o.Store, Torrents: o.Integrations, Plarr: s.plarr,
	}
	s.progress = &progress.Service{Store: o.Store, Catalog: s.catalog, Log: o.Log}
	s.lists = &lists.Service{Store: o.Store, TMDB: o.TMDB, Catalog: s.catalog}
	s.images = &images.Cache{Dir: o.Config.ImageCacheDir, BaseURL: o.Config.TMDBImageBaseURL, HTTP: o.HTTP, Store: o.Store, Log: o.Log}
	s.streaming, s.stopStreams = context.WithCancel(context.Background())
	return s
}

// StopStreams ends the answers that could go on for minutes, so that they do
// not hold up a shutdown.
func (s *Server) StopStreams() { s.stopStreams() }

// streamContext is the context of a request that StopStreams also ends.
func (s *Server) streamContext(r *http.Request) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(r.Context())
	stop := context.AfterFunc(s.streaming, cancel)
	if s.streaming.Err() != nil {
		cancel()
	}
	return ctx, func() { stop(); cancel() }
}
