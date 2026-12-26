package lists

import (
	"slices"
	"testing"

	"github.com/victor141516/Nestrr/internal/store"
)

func TestBulkTitleCandidatesRemoveParenthesesFromTheRight(t *testing.T) {
	got := titleCandidates("La Odisea (2026) (The Asylum)")
	want := []string{
		"La Odisea (2026) (The Asylum)",
		"La Odisea (2026)",
		"La Odisea",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("bulk title candidates = %#v, want %#v", got, want)
	}
}

func TestFindStoredBulkMatchUsesLocalizedAndEnglishTitles(t *testing.T) {
	documents := []store.MetadataDocument{
		{MediaType: "movie", TMDBID: 550, Language: "es-ES", Payload: []byte(`{"id":550,"title":"El club de la lucha","original_title":"Fight Club","popularity":50}`)},
		{MediaType: "movie", TMDBID: 550, Language: "en-US", Payload: []byte(`{"id":550,"title":"Fight Club","original_title":"Fight Club","popularity":50}`)},
	}
	index := titleIndex{}
	for _, document := range documents {
		index.add(document)
	}
	for _, input := range []string{"El club de la lucha", "Fight Club", "Fight Club (1999) (4K)"} {
		match, found := index.find(input, "es-ES")
		if !found || match.ID != 550 || match.MediaType != "movie" {
			t.Fatalf("%q did not resolve to the cached movie: found=%v match=%#v", input, found, match)
		}
	}
}
