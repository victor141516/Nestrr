package recommendations

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strconv"

	"github.com/victor141516/Nestrr/internal/store"
)

type signalSet struct {
	Genres, Keywords, Actors, Directors, Companies map[int]bool
}

func (s signalSet) counts() SignalCounts {
	return SignalCounts{Genres: len(s.Genres), Keywords: len(s.Keywords), Actors: len(s.Actors), Directors: len(s.Directors), Companies: len(s.Companies)}
}

func signalsForSeeds(featuresByKey map[store.CatalogKey]store.CatalogFeatures, seeds []store.RecommendationSeed) signalSet {
	result := signalSet{Genres: map[int]bool{}, Keywords: map[int]bool{}, Actors: map[int]bool{}, Directors: map[int]bool{}, Companies: map[int]bool{}}
	for _, seed := range seeds {
		features, ok := featuresByKey[seed.CatalogKey]
		if !ok {
			continue
		}
		addIDs(result.Genres, features.Genres)
		addIDs(result.Keywords, features.Keywords)
		addIDs(result.Actors, features.Cast)
		addIDs(result.Directors, features.Directors)
		addIDs(result.Companies, features.Companies)
	}
	return result
}

func addIDs(target map[int]bool, values []int) {
	for _, value := range values {
		if value > 0 {
			target[value] = true
		}
	}
}

type discoveryTask struct {
	MediaType, SignalType string
	SignalID              int
}

func discoveryTasks(signals signalSet) []discoveryTask {
	tasks := []discoveryTask{}
	for _, mediaType := range []string{"movie", "tv"} {
		for _, definition := range []struct {
			name string
			ids  map[int]bool
		}{{"genre", signals.Genres}, {"keyword", signals.Keywords}, {"company", signals.Companies}, {"actor", signals.Actors}, {"director", signals.Directors}} {
			ids := make([]int, 0, len(definition.ids))
			for id := range definition.ids {
				ids = append(ids, id)
			}
			sort.Ints(ids)
			for _, id := range ids {
				tasks = append(tasks, discoveryTask{MediaType: mediaType, SignalType: definition.name, SignalID: id})
			}
		}
	}
	return tasks
}

func (s *Service) discoverTask(ctx context.Context, task discoveryTask) ([]store.CatalogKey, error) {
	if task.MediaType == "tv" && (task.SignalType == "actor" || task.SignalType == "director") {
		return s.discoverPersonTV(ctx, task)
	}
	cursor, err := s.Store.RecommendationDiscoveryPage(ctx, task.MediaType, task.SignalType, task.SignalID, "popularity.desc")
	if err != nil {
		return nil, err
	}
	pages := []int{1}
	if cursor > 1 {
		pages = append(pages, cursor)
	}
	seen := map[store.CatalogKey]bool{}
	keys := []store.CatalogKey{}
	lastTotalPages := 500
	for _, page := range pages {
		query := url.Values{"sort_by": {"popularity.desc"}, "include_adult": {"false"}, "page": {strconv.Itoa(page)}}
		parameter := map[string]string{"genre": "with_genres", "keyword": "with_keywords", "company": "with_companies", "actor": "with_cast", "director": "with_crew"}[task.SignalType]
		query.Set(parameter, strconv.Itoa(task.SignalID))
		response, requestErr := s.tmdbGet(ctx, "/discover/"+task.MediaType, query)
		if requestErr != nil {
			return nil, requestErr
		}
		var listing struct {
			Page       int `json:"page"`
			TotalPages int `json:"total_pages"`
			Results    []struct {
				ID int `json:"id"`
			} `json:"results"`
		}
		if err := json.Unmarshal(response, &listing); err != nil {
			return nil, err
		}
		if listing.TotalPages > 0 {
			lastTotalPages = listing.TotalPages
		}
		for _, result := range listing.Results {
			key := store.CatalogKey{MediaType: task.MediaType, TMDBID: result.ID}
			if result.ID > 0 && !seen[key] {
				seen[key] = true
				keys = append(keys, key)
			}
		}
	}
	next := cursor + 1
	if cursor == 1 {
		next = 2
	}
	if next > lastTotalPages || next > 500 {
		next = 1
	}
	if err := s.Store.SetRecommendationDiscoveryPage(ctx, task.MediaType, task.SignalType, task.SignalID, "popularity.desc", next); err != nil {
		return nil, err
	}
	return keys, nil
}

func (s *Service) discoverPersonTV(ctx context.Context, task discoveryTask) ([]store.CatalogKey, error) {
	response, err := s.tmdbGet(ctx, fmt.Sprintf("/person/%d/tv_credits", task.SignalID), url.Values{"language": {"en-US"}})
	if err != nil {
		return nil, err
	}
	var credits struct {
		Cast []struct {
			ID int `json:"id"`
		} `json:"cast"`
		Crew []struct {
			ID  int    `json:"id"`
			Job string `json:"job"`
		} `json:"crew"`
	}
	if err := json.Unmarshal(response, &credits); err != nil {
		return nil, err
	}
	keys := []store.CatalogKey{}
	seen := map[int]bool{}
	if task.SignalType == "actor" {
		for _, item := range credits.Cast {
			if item.ID > 0 && !seen[item.ID] {
				seen[item.ID] = true
				keys = append(keys, store.CatalogKey{MediaType: "tv", TMDBID: item.ID})
			}
		}
	} else {
		for _, item := range credits.Crew {
			if item.ID > 0 && !seen[item.ID] {
				seen[item.ID] = true
				keys = append(keys, store.CatalogKey{MediaType: "tv", TMDBID: item.ID})
			}
		}
	}
	return keys, nil
}
