// Package catalog interprets the documents of TMDB: it serves them, indexes
// what they say and completes them with ratings.
package catalog

import (
	"cmp"
	"strings"

	"github.com/victor141516/Nestrr/internal/store"
)

// Document is what Nestrr reads from the TMDB document of a movie or a show,
// be it complete or part of a listing.
type Document struct {
	ID             int     `json:"id"`
	MediaType      string  `json:"media_type"`
	Title          string  `json:"title"`
	Name           string  `json:"name"`
	OriginalTitle  string  `json:"original_title"`
	OriginalName   string  `json:"original_name"`
	Overview       string  `json:"overview"`
	PosterPath     string  `json:"poster_path"`
	ReleaseDate    string  `json:"release_date"`
	FirstAirDate   string  `json:"first_air_date"`
	VoteAverage    float64 `json:"vote_average"`
	VoteCount      int     `json:"vote_count"`
	Popularity     float64 `json:"popularity"`
	Runtime        int     `json:"runtime"`
	EpisodeRuntime []int   `json:"episode_run_time"`
}

// Titles returns every title that the document gives.
func (d Document) Titles() []string {
	return []string{d.Title, d.Name, d.OriginalTitle, d.OriginalName}
}

// ListItem returns the snapshot that lists keep of a title.
func (d Document) ListItem() store.MediaListItem {
	item := store.MediaListItem{
		MediaType: d.MediaType, TMDBID: d.ID,
		Title: cmp.Or(d.Title, d.Name), OriginalTitle: cmp.Or(d.OriginalTitle, d.OriginalName),
		Overview: d.Overview, PosterPath: d.PosterPath, ReleaseDate: cmp.Or(d.ReleaseDate, d.FirstAirDate),
		VoteAverage: d.VoteAverage, VoteCount: d.VoteCount, Popularity: d.Popularity, Runtime: d.Runtime,
	}
	if item.Runtime == 0 && len(d.EpisodeRuntime) > 0 {
		item.Runtime = d.EpisodeRuntime[0]
	}
	return item
}

// Translation is one of the languages of a complete document.
type Translation struct {
	Language string `json:"iso_639_1"`
	Data     struct {
		Title    string `json:"title"`
		Name     string `json:"name"`
		Overview string `json:"overview"`
	} `json:"data"`
}

// Title returns the translated title, which shows call name.
func (t Translation) Title() string {
	return cmp.Or(strings.TrimSpace(t.Data.Title), strings.TrimSpace(t.Data.Name))
}

type Translations struct {
	Results []Translation `json:"translations"`
}

// For returns the translation to a language, whatever its region.
func (t Translations) For(language string) (Translation, bool) {
	primary := PrimaryLanguage(language)
	for _, translation := range t.Results {
		if strings.EqualFold(translation.Language, primary) {
			return translation, true
		}
	}
	return Translation{}, false
}

// PrimaryLanguage returns the language of a tag without its region.
func PrimaryLanguage(tag string) string {
	primary, _, _ := strings.Cut(store.NormalizeLanguage(tag), "-")
	return primary
}
