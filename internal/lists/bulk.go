package lists

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/victor141516/Nestrr/internal/catalog"
	"github.com/victor141516/Nestrr/internal/store"
)

// BulkStatus is a step in the import of a title.
type BulkStatus string

const (
	BulkDatabaseSearch BulkStatus = "database_search"
	BulkDatabaseMatch  BulkStatus = "database_match"
	BulkDatabaseMiss   BulkStatus = "database_miss"
	BulkTMDBSearch     BulkStatus = "tmdb_search"
	BulkTMDBMatch      BulkStatus = "tmdb_match"
	BulkSaved          BulkStatus = "saved"
	BulkNotFound       BulkStatus = "not_found"
	BulkFailed         BulkStatus = "error"
	BulkComplete       BulkStatus = "complete"
)

// BulkEvent reports a step to the client.
type BulkEvent struct {
	Index  int                  `json:"index,omitempty"`
	Input  string               `json:"input,omitempty"`
	Status BulkStatus           `json:"status"`
	Source string               `json:"source,omitempty"`
	Added  bool                 `json:"added,omitempty"`
	Item   *store.MediaListItem `json:"item,omitempty"`
	Error  string               `json:"error,omitempty"`
}

// BulkImport is an import that is ready to begin.
type BulkImport struct {
	service *Service
	user    store.User
	listID  int64
	stored  titleIndex
}

const fallbackLanguage = "en-US"

// PrepareBulkImport checks the list and reads the titles that are stored.
func (s *Service) PrepareBulkImport(ctx context.Context, user store.User, listID int64) (*BulkImport, error) {
	if _, err := s.Store.MediaListByID(ctx, user.ID, listID); err != nil {
		return nil, err
	}
	documents, err := s.Store.MediaMetadata(ctx, user.Language, fallbackLanguage)
	if err != nil {
		return nil, err
	}
	stored := titleIndex{}
	for _, document := range documents {
		stored.add(document)
	}
	return &BulkImport{service: s, user: user, listID: listID, stored: stored}, nil
}

// Run looks for every title, first in the database and then in TMDB, and adds
// what it finds to the list. It stops when emit fails or the context ends.
func (b *BulkImport) Run(ctx context.Context, titles []string, emit func(BulkEvent) error) error {
	for index, title := range titles {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := b.importTitle(ctx, BulkEvent{Index: index, Input: title}, emit); err != nil {
			return err
		}
	}
	return emit(BulkEvent{Status: BulkComplete})
}

// importTitle only returns the errors of emit: the rest concern this title, and
// are part of the report.
func (b *BulkImport) importTitle(ctx context.Context, event BulkEvent, emit func(BulkEvent) error) error {
	step := func(status BulkStatus) error {
		event.Status = status
		return emit(event)
	}
	failed := func(err error) error {
		event.Item, event.Error = nil, err.Error()
		return step(BulkFailed)
	}
	if err := step(BulkDatabaseSearch); err != nil {
		return err
	}
	document, found := b.stored.find(event.Input, b.user.Language)
	if found {
		event.Source = "database"
		if err := step(BulkDatabaseMatch); err != nil {
			return err
		}
	} else {
		if err := step(BulkDatabaseMiss); err != nil {
			return err
		}
		if err := step(BulkTMDBSearch); err != nil {
			return err
		}
		event.Source = "tmdb"
		var err error
		document, found, err = b.searchTMDB(ctx, event.Input)
		if err != nil {
			return failed(err)
		}
		if !found {
			return step(BulkNotFound)
		}
		item := document.ListItem()
		event.Item = &item
		if err := step(BulkTMDBMatch); err != nil {
			return err
		}
	}
	item := document.ListItem()
	added, addedAt, err := b.service.Store.AddMediaListItem(ctx, b.user.ID, b.listID, item)
	if err != nil {
		return failed(err)
	}
	item.AddedAt = addedAt
	event.Added, event.Item = added, &item
	return step(BulkSaved)
}

// searchTMDB finds a title and stores its document, so that repeating the title
// finds it in the database.
func (b *BulkImport) searchTMDB(ctx context.Context, title string) (catalog.Document, bool, error) {
	s := b.service
	answer, err := s.TMDB.Get(ctx, "/search/multi", url.Values{"query": {title}, "language": {b.user.Language}}, false)
	if err != nil {
		return catalog.Document{}, false, err
	}
	match, found := bestMatch(title, answer.Body)
	if !found {
		return match, false, nil
	}
	languages := []string{b.user.Language}
	if !strings.EqualFold(b.user.Language, fallbackLanguage) {
		languages = append(languages, fallbackLanguage)
	}
	localized := match
	for _, language := range languages {
		detail, err := s.TMDB.Get(ctx, fmt.Sprintf("/%s/%d", match.MediaType, match.ID), url.Values{"language": {language}}, false)
		if err != nil && language == b.user.Language {
			return match, false, err
		}
		if err != nil {
			continue // the other language is only a help for later searches
		}
		if err := s.Catalog.StoreDocument(ctx, store.CatalogKey{MediaType: match.MediaType, TMDBID: match.ID}, language, detail.Body); err != nil {
			return match, false, err
		}
		document, ok := b.stored.add(store.MetadataDocument{MediaType: match.MediaType, TMDBID: match.ID, Language: language, Payload: detail.Body})
		if ok && language == b.user.Language {
			localized = document
		}
	}
	return localized, true, nil
}

// bestMatch prefers the result with the exact title to the first one.
func bestMatch(title string, listing []byte) (catalog.Document, bool) {
	var answer struct {
		Results []catalog.Document `json:"results"`
	}
	if json.Unmarshal(listing, &answer) != nil {
		return catalog.Document{}, false
	}
	results := slices.DeleteFunc(answer.Results, func(d catalog.Document) bool {
		return d.ID <= 0 || (d.MediaType != "movie" && d.MediaType != "tv")
	})
	if len(results) == 0 {
		return catalog.Document{}, false
	}
	exact := slices.IndexFunc(results, func(d catalog.Document) bool {
		return slices.ContainsFunc(d.Titles(), func(name string) bool { return store.NormalizeName(name) == store.NormalizeName(title) })
	})
	return results[max(exact, 0)], true
}

// titleIndex finds stored documents by any of their titles.
type titleIndex map[string][]indexedDocument

type indexedDocument struct {
	catalog.Document
	language string
}

func (index titleIndex) add(stored store.MetadataDocument) (catalog.Document, bool) {
	var document catalog.Document
	if json.Unmarshal(stored.Payload, &document) != nil || document.ID <= 0 {
		return document, false
	}
	document.MediaType = stored.MediaType
	for _, title := range document.Titles() {
		if name := store.NormalizeName(title); name != "" {
			index[name] = append(index[name], indexedDocument{document, stored.Language})
		}
	}
	return document, true
}

// find returns the most popular title with that name, preferably among the
// documents in the language of the user.
func (index titleIndex) find(title, language string) (catalog.Document, bool) {
	for _, candidate := range titleCandidates(title) {
		matches := index[store.NormalizeName(candidate)]
		if len(matches) == 0 {
			continue
		}
		rank := func(d indexedDocument) int {
			if strings.EqualFold(d.language, language) {
				return 0
			}
			return 1
		}
		best := slices.MinFunc(matches, func(a, b indexedDocument) int {
			return cmp.Or(cmp.Compare(rank(a), rank(b)), cmp.Compare(b.Popularity, a.Popularity))
		})
		return best.Document, true
	}
	return catalog.Document{}, false
}

var parentheses = regexp.MustCompile(`\s*\([^()]*\)`)

// titleCandidates returns the title followed by what remains of it without its
// last parentheses, one after another: "Title (2026) (4K)".
func titleCandidates(title string) []string {
	current := strings.TrimSpace(title)
	candidates := []string{current}
	for {
		found := parentheses.FindAllStringIndex(current, -1)
		if len(found) == 0 {
			return candidates
		}
		last := found[len(found)-1]
		current = strings.Join(strings.Fields(current[:last[0]]+" "+current[last[1]:]), " ")
		if current != "" {
			candidates = append(candidates, current)
		}
	}
}
