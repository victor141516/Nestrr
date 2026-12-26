package catalog

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/url"
	"slices"
	"strings"

	"github.com/victor141516/Nestrr/internal/ratings"
	"github.com/victor141516/Nestrr/internal/store"
	"github.com/victor141516/Nestrr/internal/tmdb"
)

// Service serves TMDB documents. Those of a title are kept in the database,
// shared by all users, until somebody asks to refresh them.
type Service struct {
	Store   *store.Store
	TMDB    *tmdb.Client
	Ratings *ratings.Service
	Log     *slog.Logger
}

// ErrUnavailable reports that TMDB could not be asked.
var ErrUnavailable = errors.New("TMDB is unavailable or not configured")

type Request struct {
	Route    Route
	Query    url.Values
	Language string // unless the query names another one
	Refresh  bool
}

type Response struct {
	Status        int
	ContentType   string
	Body          []byte
	Stored, Stale bool
}

// Fetch returns the document that a route names. Answers other than success
// are passed on as they are.
func (s *Service) Fetch(ctx context.Context, request Request) (Response, error) {
	route, query := request.Route, maps.Clone(request.Query)
	if query == nil {
		query = url.Values{}
	}
	language := store.NormalizeLanguage(cmp.Or(query.Get("language"), request.Language))
	query.Set("language", language)
	// append_to_response asks for a richer document than the shared one. It is
	// neither answered with that, nor stored in its place.
	shared := route.Detail && query.Get("append_to_response") == ""
	if shared && !request.Refresh {
		if payload, err := s.Store.GetMetadata(ctx, route.Kind, route.ID, language); err == nil {
			return Response{Status: 200, ContentType: "application/json", Body: s.EnrichRatings(ctx, route, payload, false), Stored: true}, nil
		}
	}
	answer, err := s.TMDB.Get(ctx, "/"+route.Path, query, request.Refresh)
	if err != nil {
		if answer.Status == 0 {
			return Response{}, ErrUnavailable
		}
		return Response{Status: answer.Status, ContentType: answer.ContentType, Body: answer.Body}, nil
	}
	s.index(ctx, route, language, answer.Body, shared)
	if shared && request.Refresh && route.Kind == "tv" {
		if err := s.refreshSeasons(ctx, route.ID, language, answer.Body); err != nil {
			s.warn("show child discovery failed", "metadata.refresh_hierarchy", route, err)
		}
	}
	return Response{
		Status: answer.Status, ContentType: answer.ContentType, Stale: answer.Stale,
		Body: s.EnrichRatings(ctx, route, answer.Body, request.Refresh),
	}, nil
}

// index stores what a fresh document says. The document is useful even if that
// fails.
func (s *Service) index(ctx context.Context, route Route, language string, payload []byte, shared bool) {
	key := store.CatalogKey{MediaType: route.Kind, TMDBID: route.ID}
	if shared {
		if err := s.StoreDocument(ctx, key, language, payload); err != nil {
			s.warn("TMDB document could not be stored", "metadata.store", route, err)
		}
	}
	if route.Resource == "credits" {
		collected, err := parseCredits(payload)
		if err == nil {
			err = s.Store.ReplaceMediaCredits(ctx, key, slices.Collect(maps.Values(collected.people)), collected.credits)
		}
		if err != nil {
			s.warn("TMDB credits could not be indexed", "credits.index", route, err)
		}
	}
	if mediaType, ok := strings.CutPrefix(strings.TrimSuffix(route.Path, "/list"), "genre/"); ok {
		var document struct {
			Genres []store.Genre `json:"genres"`
		}
		err := json.Unmarshal(payload, &document)
		if err == nil {
			err = s.Store.PutGenreCatalog(ctx, mediaType, language, document.Genres)
		}
		if err != nil {
			s.warn("TMDB genres could not be indexed", "genres.index", route, err)
		}
	}
}

// StoreDocument keeps the document of a title, season or episode for all users,
// together with what it says about its companies.
func (s *Service) StoreDocument(ctx context.Context, key store.CatalogKey, language string, payload []byte) error {
	if err := s.Store.PutMetadata(ctx, key.MediaType, key.TMDBID, language, payload); err != nil || key.MediaType != "movie" {
		return err
	}
	companies, err := parseMovieCompanies(payload)
	if err != nil {
		return err
	}
	return s.Store.ReplaceMediaCompanies(ctx, key, companies)
}

func (s *Service) refreshSeasons(ctx context.Context, showID int, language string, payload []byte) error {
	seasons, err := SeasonNumbers(payload)
	if err != nil {
		return err
	}
	for _, season := range seasons {
		answer, err := s.season(ctx, showID, season, language, true)
		if err != nil {
			return err
		}
		if err = s.StoreDocument(ctx, store.CatalogKey{MediaType: "season", TMDBID: store.SeasonMetadataID(showID, season)}, language, answer.Body); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) season(ctx context.Context, showID, season int, language string, refresh bool) (tmdb.Response, error) {
	return s.TMDB.Get(ctx, fmt.Sprintf("/tv/%d/season/%d", showID, season), url.Values{"language": {language}}, refresh)
}

// SeasonNumbers returns the seasons that the document of a show lists. Season 0
// contains the specials.
func SeasonNumbers(show []byte) ([]int, error) {
	var document struct {
		Seasons []struct {
			Number int `json:"season_number"`
		} `json:"seasons"`
	}
	err := json.Unmarshal(show, &document)
	numbers := make([]int, 0, len(document.Seasons))
	for _, season := range document.Seasons {
		if season.Number >= 0 {
			numbers = append(numbers, season.Number)
		}
	}
	return numbers, err
}

// Snapshot returns what lists keep of a title, in the language of the user. An
// unknown title is only identified, and reported as not found.
func (s *Service) Snapshot(ctx context.Context, language string, key store.CatalogKey) (store.MediaListItem, bool) {
	snapshots, _ := s.Snapshots(ctx, language, []store.CatalogKey{key})
	if item, ok := snapshots[key]; ok {
		return item, true
	}
	return store.MediaListItem{MediaType: key.MediaType, TMDBID: key.TMDBID, Title: fmt.Sprintf("%s %d", strings.ToUpper(key.MediaType), key.TMDBID)}, false
}

// Snapshots returns the snapshots of the titles that are stored.
func (s *Service) Snapshots(ctx context.Context, language string, keys []store.CatalogKey) (map[store.CatalogKey]store.MediaListItem, error) {
	documents, err := s.Store.MetadataByKeys(ctx, language, keys)
	snapshots := make(map[store.CatalogKey]store.MediaListItem, len(documents))
	for key, payload := range documents {
		var document Document
		if json.Unmarshal(payload, &document) == nil {
			document.MediaType, document.ID = key.MediaType, key.TMDBID
			snapshots[key] = document.ListItem()
		}
	}
	return snapshots, err
}

func (s *Service) warn(message, operation string, route Route, err error) {
	if s.Log != nil {
		s.Log.Warn(message, "operation", operation, "path", route.Path, "error", err)
	}
}
