package availability

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"

	"github.com/victor141516/Nestrr/internal/media"
)

// LibraryItem is a file of the library with the title that TMDB finds for it.
type LibraryItem struct {
	media.LibraryEntry
	TMDBID    int             `json:"tmdbId,omitempty"`
	MediaType string          `json:"mediaType,omitempty"`
	Metadata  json.RawMessage `json:"metadata,omitempty"`
}

// Library returns every file of the library.
func (r *Resolver) Library(ctx context.Context, language string) ([]LibraryItem, error) {
	entries, err := r.Media.Enumerate()
	if err != nil {
		return nil, err
	}
	type match struct {
		id       int
		document json.RawMessage
	}
	matches := map[string]match{} // the episodes of a show share theirs
	items := make([]LibraryItem, 0, len(entries))
	for _, entry := range entries {
		item := LibraryItem{LibraryEntry: entry, MediaType: "movie"}
		name := entry.Title
		if entry.Kind == "episode" {
			item.MediaType, name = "tv", entry.Show
		}
		key := fmt.Sprintf("%s:%d:%s", item.MediaType, entry.Year, name)
		found, known := matches[key]
		if !known {
			found.id, found.document = r.identify(ctx, item.MediaType, name, entry.Year, language)
			matches[key] = found
		}
		item.TMDBID, item.Metadata = found.id, found.document
		items = append(items, item)
	}
	return items, ctx.Err()
}

func (r *Resolver) identify(ctx context.Context, mediaType, name string, year int, language string) (int, json.RawMessage) {
	query := url.Values{"language": {language}, "query": {name}}
	if year > 0 {
		query.Set("primary_release_year", strconv.Itoa(year))
	}
	answer, err := r.TMDB.Get(ctx, "/search/"+mediaType, query, false)
	if err != nil {
		return 0, nil
	}
	var listing struct {
		Results []json.RawMessage `json:"results"`
	}
	if json.Unmarshal(answer.Body, &listing) != nil || len(listing.Results) == 0 {
		return 0, nil
	}
	var title struct {
		ID int `json:"id"`
	}
	_ = json.Unmarshal(listing.Results[0], &title)
	return title.ID, listing.Results[0]
}
