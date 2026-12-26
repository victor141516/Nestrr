package server

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/victor141516/Nestrr/internal/catalog"
)

func (s *Server) fetchCatalog(w http.ResponseWriter, r *http.Request) {
	route, ok := catalog.ParseRoute(strings.TrimPrefix(chi.URLParam(r, "*"), "/"))
	if !ok {
		problem(w, http.StatusNotFound, "catalog_route_not_found", "Unknown catalog operation.")
		return
	}
	query := r.URL.Query()
	refresh := query.Get("refresh") == "true"
	query.Del("refresh")
	answer, err := s.catalog.Fetch(r.Context(), catalog.Request{Route: route, Query: query, Language: sessionOf(r).Language, Refresh: refresh})
	if err != nil {
		s.fail(w, r, err, on(catalog.ErrUnavailable, http.StatusServiceUnavailable, "tmdb_unavailable", "TMDB is unavailable or not configured."))
		return
	}
	if answer.Stored {
		w.Header().Set("X-Nestrr-Metadata", "stored")
	}
	if answer.Stale {
		w.Header().Set("X-Nestrr-Cache", "stale")
	}
	jsonBytes(w, answer.Status, answer.ContentType, answer.Body)
}

// listing answers like a TMDB listing of a single page.
func listing(w http.ResponseWriter, results any, total int) {
	jsonResponse(w, http.StatusOK, map[string]any{"page": 1, "total_pages": 1, "total_results": total, "results": results})
}

func (s *Server) localCatalogSearch(w http.ResponseWriter, r *http.Request) {
	kind := chi.URLParam(r, "kind")
	if kind != "movie" && kind != "tv" {
		problem(w, http.StatusBadRequest, "invalid_media_type", "Media type must be movie or tv.")
		return
	}
	query := strings.TrimSpace(r.URL.Query().Get("query"))
	if query == "" {
		listing(w, []catalog.Card{}, 0)
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	cards, total, err := s.catalog.SearchLocal(r.Context(), kind, query, sessionOf(r).Language, limit)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	listing(w, cards, total)
}

func (s *Server) recommendations(w http.ResponseWriter, r *http.Request) {
	mediaType := "movie"
	if r.URL.Query().Get("kind") == "tv" {
		mediaType = "tv"
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	user := sessionOf(r).User
	items, err := s.Recommendations.Recommend(r.Context(), user.ID, user.Language, mediaType, limit)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	jsonResponse(w, http.StatusOK, map[string]any{"results": items, "total_results": len(items), "media_type": mediaType})
}
