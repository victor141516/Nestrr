package catalog

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/victor141516/Nestrr/internal/store"
)

const (
	personSearchTTL  = 7 * 24 * time.Hour
	companySearchTTL = 30 * 24 * time.Hour
)

// ErrUpstream reports that TMDB did not answer a search.
var ErrUpstream = errors.New("TMDB did not answer the request")

// SearchPeople searches people in TMDB, or returns the results of the last time
// somebody searched the same.
func (s *Service) SearchPeople(ctx context.Context, query, language string) (people []store.Person, cached bool, err error) {
	if people, cached, err = s.Store.CachedPersonSearch(ctx, query, language, personSearchTTL); cached || err != nil {
		return people, cached, err
	}
	var document struct {
		Results []person `json:"results"`
	}
	if err = s.search(ctx, "/search/person", url.Values{"query": {query}, "language": {language}, "include_adult": {"false"}, "page": {"1"}}, &document); err != nil {
		return nil, false, err
	}
	people = make([]store.Person, 0, len(document.Results))
	for _, p := range document.Results {
		if p.valid() && !p.Adult {
			people = append(people, p.stored())
		}
	}
	return people, false, s.Store.PutPersonSearch(ctx, query, language, people)
}

// SearchCompanies is SearchPeople for companies.
func (s *Service) SearchCompanies(ctx context.Context, query, language string) (companies []store.Company, cached bool, err error) {
	if companies, cached, err = s.Store.CachedCompanySearch(ctx, query, language, companySearchTTL); cached || err != nil {
		return companies, cached, err
	}
	var document struct {
		Results []company `json:"results"`
	}
	if err = s.search(ctx, "/search/company", url.Values{"query": {query}, "language": {language}, "page": {"1"}}, &document); err != nil {
		return nil, false, err
	}
	companies = storedCompanies(document.Results)
	return companies, false, s.Store.PutCompanySearch(ctx, query, language, companies)
}

func (s *Service) search(ctx context.Context, path string, query url.Values, document any) error {
	answer, err := s.TMDB.Get(ctx, path, query, false)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrUpstream, err)
	}
	return json.Unmarshal(answer.Body, document)
}

// ErrDirectorCredits reports that the movies of a director are unknown.
var ErrDirectorCredits = errors.New("director credits could not be loaded")

const (
	directedPageSize = 20
	// maxDiscoveredPages limits how far a rare combination is searched.
	maxDiscoveredPages = 50
)

// DiscoverDirected is the discover operation for movies directed by all of the
// given people. TMDB can only filter by crew, which includes other jobs, so its
// pages are filtered and put together again.
func (s *Service) DiscoverDirected(ctx context.Context, directors []int, query url.Values, page int, language string) ([]byte, error) {
	names := make([]string, len(directors))
	for i, id := range directors {
		names[i] = strconv.Itoa(id)
	}
	query = maps.Clone(query)
	query.Set("language", cmp.Or(query.Get("language"), language))
	query.Set("with_crew", strings.Join(names, ","))
	directed, err := s.directedBy(ctx, directors, language)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrDirectorCredits, err)
	}
	start := (page - 1) * directedPageSize
	end := start + directedPageSize
	matches := []json.RawMessage{}
	next, pages := 1, 1
	for ; next <= pages && next <= maxDiscoveredPages && len(matches) <= end; next++ {
		query.Set("page", strconv.Itoa(next))
		var listing struct {
			TotalPages int               `json:"total_pages"`
			Results    []json.RawMessage `json:"results"`
		}
		if err := s.search(ctx, "/discover/movie", query, &listing); err != nil {
			return nil, err
		}
		pages = listing.TotalPages
		for _, raw := range listing.Results {
			var movie struct {
				ID int `json:"id"`
			}
			if json.Unmarshal(raw, &movie) == nil && directed(movie.ID) {
				matches = append(matches, raw)
			}
		}
	}
	start, end = min(start, len(matches)), min(end, len(matches))
	totalPages, totalResults := page, len(matches)
	if len(matches) > end || next <= pages {
		totalPages, totalResults = page+1, max(totalResults, end+1)
	}
	payload, err := json.Marshal(map[string]any{"page": page, "total_pages": totalPages, "total_results": totalResults, "results": matches[start:end]})
	if err != nil {
		return nil, err
	}
	return s.EnrichRatings(ctx, Route{Path: "discover/movie"}, payload, false), nil
}

// directedBy returns a function that tells whether all of the people directed
// a movie.
func (s *Service) directedBy(ctx context.Context, directors []int, language string) (func(movieID int) bool, error) {
	count := map[int]int{}
	for _, director := range directors {
		var document struct {
			Crew []struct {
				ID  int    `json:"id"`
				Job string `json:"job"`
			} `json:"crew"`
		}
		if err := s.search(ctx, fmt.Sprintf("/person/%d/movie_credits", director), url.Values{"language": {language}}, &document); err != nil {
			return nil, err
		}
		movies := map[int]bool{}
		for _, credit := range document.Crew {
			if credit.ID > 0 && credit.Job == "Director" && !movies[credit.ID] {
				movies[credit.ID] = true
				count[credit.ID]++
			}
		}
	}
	return func(movieID int) bool { return count[movieID] == len(directors) }, nil
}
