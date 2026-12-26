package server

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/victor141516/Nestrr/internal/catalog"
	"github.com/victor141516/Nestrr/internal/store"
)

func parsePositiveIDs(raw string, maximum int) ([]int, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	seen := map[int]bool{}
	ids := []int{}
	for _, part := range strings.Split(raw, ",") {
		id, err := strconv.Atoi(strings.TrimSpace(part))
		if err != nil || id <= 0 {
			return nil, fmt.Errorf("identifiers must be positive integers")
		}
		if !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	if len(ids) > maximum {
		return nil, fmt.Errorf("at most %d identifiers are allowed", maximum)
	}
	return ids, nil
}

const maxSearchResults = 30

// searchTerms reads what a search by name needs, or answers what is missing.
func searchTerms(w http.ResponseWriter, r *http.Request, tooShort string) (query string, limit int, ok bool) {
	query = strings.TrimSpace(r.URL.Query().Get("q"))
	if len([]rune(query)) < 2 {
		problem(w, http.StatusBadRequest, tooShort, "Enter at least two characters.")
		return "", 0, false
	}
	limit = 12
	if requested, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && requested > 0 {
		limit = min(requested, maxSearchResults)
	}
	return query, limit, true
}

// requestedIDs answers a request for known identifiers, and tells whether it
// was one.
func requestedIDs[T any](s *Server, w http.ResponseWriter, r *http.Request, invalid string, load func(context.Context, []int) ([]T, error)) bool {
	raw := strings.TrimSpace(r.URL.Query().Get("ids"))
	if raw == "" {
		return false
	}
	ids, err := parsePositiveIDs(raw, 50)
	if err != nil {
		problem(w, http.StatusBadRequest, invalid, err.Error())
		return true
	}
	results, err := load(r.Context(), ids)
	if err != nil {
		s.fail(w, r, err)
		return true
	}
	jsonResponse(w, http.StatusOK, map[string]any{"results": results})
	return true
}

func (s *Server) keywordSearch(w http.ResponseWriter, r *http.Request) {
	updatedAt, err := s.Keywords.UpdatedAt(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if updatedAt.IsZero() {
		problem(w, http.StatusServiceUnavailable, "keyword_catalog_unavailable", "The keyword catalog is unavailable.")
		return
	}
	if requestedIDs(s, w, r, "invalid_keyword_ids", s.Keywords.ByIDs) {
		return
	}
	query, limit, ok := searchTerms(w, r, "keyword_query_too_short")
	if !ok {
		return
	}
	search, phase := s.Keywords.Prefix, "prefix"
	switch r.URL.Query().Get("phase") {
	case "", "prefix":
	case "contains":
		search, phase = s.Keywords.Contains, "contains"
	default:
		problem(w, http.StatusBadRequest, "invalid_keyword_phase", "Keyword search phase must be prefix or contains.")
		return
	}
	results, err := search(r.Context(), query, limit)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	jsonResponse(w, http.StatusOK, map[string]any{"results": results, "phase": phase, "updatedAt": updatedAt.UTC().Format(time.RFC3339)})
}

// nameSearch is a search that first looks in the database and then, if the
// client asks for that phase, in TMDB.
type nameSearch[T any] struct {
	tooShort, invalidPhase, phaseMessage string
	failed, failedMessage                string
	local                                func(ctx context.Context, query string, limit int) ([]T, error)
	remote                               func(ctx context.Context, query, language string) ([]T, bool, error)
}

func answerNameSearch[T any](s *Server, w http.ResponseWriter, r *http.Request, search nameSearch[T]) {
	query, limit, ok := searchTerms(w, r, search.tooShort)
	if !ok {
		return
	}
	switch r.URL.Query().Get("phase") {
	case "", "local":
		results, err := search.local(r.Context(), query, limit)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		jsonResponse(w, http.StatusOK, map[string]any{"results": results, "phase": "local"})
	case "remote":
		results, cached, err := search.remote(r.Context(), query, sessionOf(r).Language)
		if err != nil {
			s.fail(w, r, err, on(catalog.ErrUpstream, http.StatusBadGateway, search.failed, search.failedMessage))
			return
		}
		jsonResponse(w, http.StatusOK, map[string]any{"results": results[:min(limit, len(results))], "phase": "remote", "cached": cached})
	default:
		problem(w, http.StatusBadRequest, search.invalidPhase, search.phaseMessage)
	}
}

func (s *Server) peopleSearch(w http.ResponseWriter, r *http.Request) {
	if requestedIDs(s, w, r, "invalid_person_ids", s.Store.PeopleByIDs) {
		return
	}
	answerNameSearch(s, w, r, nameSearch[store.Person]{
		tooShort: "person_query_too_short", invalidPhase: "invalid_person_phase", phaseMessage: "Person search phase must be local or remote.",
		failed: "person_search_failed", failedMessage: "People could not be searched.",
		local: s.Store.SearchPeople, remote: s.catalog.SearchPeople,
	})
}

func (s *Server) companySearch(w http.ResponseWriter, r *http.Request) {
	if requestedIDs(s, w, r, "invalid_company_ids", s.Store.CompaniesByIDs) {
		return
	}
	answerNameSearch(s, w, r, nameSearch[store.Company]{
		tooShort: "company_query_too_short", invalidPhase: "invalid_company_phase", phaseMessage: "Company search phase must be local or remote.",
		failed: "company_search_failed", failedMessage: "Companies could not be searched.",
		local: s.Store.SearchCompanies, remote: s.catalog.SearchCompanies,
	})
}

func (s *Server) localMediaByPeople(w http.ResponseWriter, r *http.Request) {
	cast, castErr := parsePositiveIDs(r.URL.Query().Get("cast"), 8)
	directors, directorErr := parsePositiveIDs(r.URL.Query().Get("directors"), 8)
	if castErr != nil || directorErr != nil {
		problem(w, http.StatusBadRequest, "invalid_people_filter", "People filters must contain positive identifiers.")
		return
	}
	results, err := s.Store.LocalMediaForPeople(r.Context(), sessionOf(r).Language, "movie", cast, directors)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	jsonResponse(w, http.StatusOK, map[string]any{"results": results})
}

func (s *Server) localMediaByCompanies(w http.ResponseWriter, r *http.Request) {
	companies, err := parsePositiveIDs(r.URL.Query().Get("companies"), 8)
	if err != nil {
		problem(w, http.StatusBadRequest, "invalid_company_filter", "Company filters must contain positive identifiers.")
		return
	}
	results, err := s.Store.LocalMediaForCompanies(r.Context(), sessionOf(r).Language, "movie", companies)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	jsonResponse(w, http.StatusOK, map[string]any{"results": results})
}

func (s *Server) discoverMoviesByPeople(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	directors, err := parsePositiveIDs(query.Get("directors"), 8)
	if err != nil || len(directors) == 0 {
		problem(w, http.StatusBadRequest, "invalid_directors", "At least one valid director is required.")
		return
	}
	page, _ := strconv.Atoi(query.Get("page"))
	query.Del("directors")
	query.Del("page")
	payload, err := s.catalog.DiscoverDirected(r.Context(), directors, query, max(page, 1), sessionOf(r).Language)
	if err != nil {
		s.fail(w, r, err,
			on(catalog.ErrDirectorCredits, http.StatusBadGateway, "director_credits_failed", "Director credits could not be loaded."),
			on(catalog.ErrUpstream, http.StatusBadGateway, "movie_discover_failed", "Movies could not be loaded."))
		return
	}
	jsonBytes(w, http.StatusOK, "application/json", payload)
}
