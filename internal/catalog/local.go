package catalog

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/victor141516/Nestrr/internal/store"
)

// Card is a title in the results of a search in the database, with the fields
// of a TMDB listing.
type Card struct {
	ID               int     `json:"id"`
	MediaType        string  `json:"media_type"`
	Title            string  `json:"title,omitempty"`
	Name             string  `json:"name,omitempty"`
	OriginalTitle    string  `json:"original_title,omitempty"`
	OriginalName     string  `json:"original_name,omitempty"`
	OriginalLanguage string  `json:"original_language,omitempty"`
	Overview         string  `json:"overview,omitempty"`
	PosterPath       string  `json:"poster_path,omitempty"`
	BackdropPath     string  `json:"backdrop_path,omitempty"`
	ReleaseDate      string  `json:"release_date,omitempty"`
	FirstAirDate     string  `json:"first_air_date,omitempty"`
	VoteAverage      float64 `json:"vote_average,omitempty"`
	VoteCount        int     `json:"vote_count,omitempty"`
	Popularity       float64 `json:"popularity,omitempty"`
	GenreIDs         []int   `json:"genre_ids,omitempty"`
}

// SearchLocal searches the titles in the database, in every language they have.
func (s *Service) SearchLocal(ctx context.Context, mediaType, query, language string, limit int) ([]Card, int, error) {
	documents, total, err := s.Store.SearchLocalCatalog(ctx, mediaType, query, language, limit)
	if err != nil {
		return nil, 0, err
	}
	cards := make([]Card, 0, len(documents))
	for _, document := range documents {
		card, err := localizedCard(document, language)
		if err != nil {
			s.Log.Warn("local catalog document could not be parsed", "operation", "catalog.local_search", "mediaType", mediaType, "tmdbId", document.TMDBID, "error", err)
			continue
		}
		cards = append(cards, card)
	}
	return cards, total, nil
}

func localizedCard(document store.LocalCatalogDocument, language string) (Card, error) {
	var payload struct {
		Card
		Genres       []store.Genre `json:"genres"`
		Translations Translations  `json:"translations"`
	}
	if err := json.Unmarshal(document.Payload, &payload); err != nil {
		return Card{}, err
	}
	card := payload.Card
	card.ID, card.MediaType, card.GenreIDs = document.TMDBID, document.MediaType, nil
	for _, genre := range payload.Genres {
		if genre.ID > 0 {
			card.GenreIDs = append(card.GenreIDs, genre.ID)
		}
	}
	if translation, ok := payload.Translations.For(language); ok {
		if title := translation.Title(); title != "" && document.MediaType == "tv" {
			card.Name = title
		} else if title != "" {
			card.Title = title
		}
		if strings.TrimSpace(translation.Data.Overview) != "" {
			card.Overview = translation.Data.Overview
		}
	}
	return card, nil
}
