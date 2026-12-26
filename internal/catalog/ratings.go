package catalog

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/victor141516/Nestrr/internal/ratings"
	"github.com/victor141516/Nestrr/internal/store"
)

const scoreField = "rotten_tomatoes_score"

// rated is a title inside a document that is being completed.
type rated struct {
	reference ratings.Reference
	item      map[string]any
}

// EnrichRatings adds the score of every title in the answer of a route.
func (s *Service) EnrichRatings(ctx context.Context, route Route, payload []byte, refresh bool) []byte {
	if !s.Ratings.Enabled() || len(payload) == 0 {
		return payload
	}
	mediaType, container := ratedTitles(route.Path)
	if mediaType == "" {
		return payload
	}
	var document map[string]any
	if json.Unmarshal(payload, &document) != nil {
		return payload
	}
	items := []any{document}
	if container != "" {
		items, _ = document[container].([]any)
	}
	titles := make([]rated, 0, len(items))
	for _, raw := range items {
		if item, ok := raw.(map[string]any); ok {
			if reference, ok := referenceTo(mediaType, item); ok {
				titles = append(titles, rated{reference, item})
			}
		}
	}
	if len(titles) == 0 {
		return payload
	}
	s.rate(ctx, titles, refresh)
	enriched, err := json.Marshal(document)
	if err != nil {
		return payload
	}
	return enriched
}

// EnrichDocuments adds their scores to documents of single titles.
func (s *Service) EnrichDocuments(ctx context.Context, mediaTypes []string, documents []*json.RawMessage) {
	if !s.Ratings.Enabled() {
		return
	}
	titles, targets := []rated{}, []*json.RawMessage{}
	for i, document := range documents {
		var item map[string]any
		if json.Unmarshal(*document, &item) != nil {
			continue
		}
		if reference, ok := referenceTo(mediaTypes[i], item); ok {
			titles, targets = append(titles, rated{reference, item}), append(targets, document)
		}
	}
	s.rate(ctx, titles, false)
	for i, title := range titles {
		if encoded, err := json.Marshal(title.item); err == nil {
			*targets[i] = encoded
		}
	}
}

// EnrichListItems adds their scores to the items of a list.
func (s *Service) EnrichListItems(ctx context.Context, items []store.MediaListItem) {
	if !s.Ratings.Enabled() || len(items) == 0 {
		return
	}
	references := make([]ratings.Reference, len(items))
	for i, item := range items {
		references[i] = ratings.Reference{MediaType: item.MediaType, TMDBID: item.TMDBID}
	}
	scores := s.Ratings.Resolve(ctx, references, false)
	for i := range items {
		if rating := scores[ratings.Key(items[i].MediaType, items[i].TMDBID)]; rating.Found {
			items[i].RottenTomatoesScore = &rating.RottenTomatoesScore
		}
	}
}

func (s *Service) rate(ctx context.Context, titles []rated, refresh bool) {
	references := make([]ratings.Reference, len(titles))
	for i, title := range titles {
		references[i] = title.reference
	}
	scores := s.Ratings.Resolve(ctx, references, refresh)
	for _, title := range titles {
		if rating := scores[ratings.Key(title.reference.MediaType, title.reference.TMDBID)]; rating.Found {
			title.item[scoreField] = rating.RottenTomatoesScore
		}
	}
}

// ratedTitles tells which titles the answer of a route contains and in which
// field, or no field if it is a title itself.
func ratedTitles(path string) (mediaType, container string) {
	parts := strings.Split(path, "/")
	recommendations := len(parts) == 3 && parts[2] == "recommendations"
	switch parts[0] {
	case "search", "discover":
		return parts[1], "results"
	case "movie", "tv":
		if len(parts) == 2 {
			return parts[0], ""
		}
		if recommendations {
			return parts[0], "results"
		}
	case "collection":
		if len(parts) == 2 {
			return "movie", "parts"
		}
		if recommendations {
			return "movie", "results"
		}
	}
	return "", ""
}

func referenceTo(mediaType string, item map[string]any) (ratings.Reference, bool) {
	id, _ := item["id"].(float64)
	imdbID, _ := item["imdb_id"].(string)
	if external, ok := item["external_ids"].(map[string]any); ok && imdbID == "" {
		imdbID, _ = external["imdb_id"].(string)
	}
	return ratings.Reference{MediaType: mediaType, TMDBID: int(id), IMDbID: imdbID}, id > 0
}
