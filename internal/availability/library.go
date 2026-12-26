package availability

import (
	"context"
	"encoding/json"

	"github.com/victor141516/Nestrr/internal/catalog"
	"github.com/victor141516/Nestrr/internal/media"
)

// LibraryItem is a file of the library with the title that it belongs to.
type LibraryItem struct {
	media.LibraryEntry
	TMDBID    int             `json:"tmdbId,omitempty"`
	MediaType string          `json:"mediaType,omitempty"`
	Metadata  json.RawMessage `json:"metadata,omitempty"`
}

// Library returns every file of the library, described in a language.
func (r *Resolver) Library(ctx context.Context, language string) ([]LibraryItem, error) {
	entries, err := r.Media.Enumerate()
	if err != nil {
		return nil, err
	}
	names := make([]libraryName, len(entries))
	positions := map[libraryName]int{} // the episodes of a show share its name
	distinct := []libraryName{}
	for i, entry := range entries {
		names[i] = libraryName{"movie", media.Name{Title: entry.Title, Year: entry.Year}}
		if entry.Kind == "episode" {
			names[i] = libraryName{"tv", media.Name{Title: entry.Show}}
		}
		if _, seen := positions[names[i]]; !seen {
			positions[names[i]] = len(distinct)
			distinct = append(distinct, names[i])
		}
	}
	found := make([]searchResult, len(distinct))
	forEach(ctx, len(distinct), func(i int) {
		title, err := r.identify(ctx, distinct[i])
		if err == nil && title.ID > 0 && catalog.PrimaryLanguage(language) != "en" {
			title = r.localize(ctx, distinct[i], title, language)
		}
		found[i] = title
	})
	items := make([]LibraryItem, len(entries))
	for i, entry := range entries {
		title := found[positions[names[i]]]
		items[i] = LibraryItem{LibraryEntry: entry, MediaType: names[i].mediaType, TMDBID: title.ID, Metadata: title.document}
	}
	return items, ctx.Err()
}
