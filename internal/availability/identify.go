package availability

import (
	"cmp"
	"context"
	"encoding/json"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/victor141516/Nestrr/internal/media"
)

// libraryLanguage is the language in which Chiprr names files.
const libraryLanguage = "en-US"

// identifyWorkers is how many names are looked up at once.
const identifyWorkers = 6

// libraryName is a name of the library, which is all that tells what a file is.
type libraryName struct {
	mediaType string
	media.Name
}

// searchResult is a title as TMDB lists it. It has no ID when there is none.
type searchResult struct {
	ID            int    `json:"id"`
	Title         string `json:"title"`
	Name          string `json:"name"`
	OriginalTitle string `json:"original_title"`
	OriginalName  string `json:"original_name"`
	document      json.RawMessage
}

// identify returns the title that a name belongs to. The first result of TMDB
// is not enough: it is often a more popular title that contains the same words.
// A name that fits no result, or could be several, stays unidentified.
func (r *Resolver) identify(ctx context.Context, name libraryName) (searchResult, error) {
	results, err := r.search(ctx, name, libraryLanguage)
	if err != nil {
		return searchResult{}, err
	}
	title := pick(name.Title, results)
	if title.ID > 0 {
		r.mu.Lock()
		if r.identified == nil {
			r.identified = map[libraryName]int{}
		}
		r.identified[name] = title.ID
		r.mu.Unlock()
	}
	return title, nil
}

// pick prefers the current title to the original one, and both to a single
// result, which TMDB may know under former names.
func pick(name string, results []searchResult) searchResult {
	named := func(title string) bool {
		wanted, err := media.SanitizeTitle(name)
		got, otherErr := media.SanitizeTitle(title)
		return err == nil && otherErr == nil && strings.EqualFold(wanted, got)
	}
	for _, result := range results {
		if named(cmp.Or(result.Title, result.Name)) {
			return result
		}
	}
	for _, result := range results {
		if named(cmp.Or(result.OriginalTitle, result.OriginalName)) {
			return result
		}
	}
	if len(results) == 1 {
		return results[0]
	}
	return searchResult{}
}

// localize returns a title in another language, if TMDB lists it there too.
func (r *Resolver) localize(ctx context.Context, name libraryName, title searchResult, language string) searchResult {
	results, err := r.search(ctx, name, language)
	if err == nil {
		for _, result := range results {
			if result.ID == title.ID {
				return result
			}
		}
	}
	return title
}

func (r *Resolver) search(ctx context.Context, name libraryName, language string) ([]searchResult, error) {
	query := url.Values{"language": {language}, "query": {name.Title}}
	if name.Year > 0 {
		query.Set("primary_release_year", strconv.Itoa(name.Year))
	}
	answer, err := r.TMDB.Get(ctx, "/search/"+name.mediaType, query, false)
	if err != nil {
		return nil, err
	}
	var listing struct {
		Results []json.RawMessage `json:"results"`
	}
	if err := json.Unmarshal(answer.Body, &listing); err != nil {
		return nil, err
	}
	results := make([]searchResult, len(listing.Results))
	for i, document := range listing.Results {
		if err := json.Unmarshal(document, &results[i]); err != nil {
			return nil, err
		}
		results[i].document = document
	}
	return results, nil
}

// namesOf returns the names in the library of a title, whatever TMDB calls it
// now. A movie is only looked for among those of its year.
func (r *Resolver) namesOf(ctx context.Context, files media.Resolver, mediaType string, id, year int) ([]media.Name, error) {
	list := files.MovieNames
	if mediaType == "tv" {
		list, year = files.ShowNames, 0
	}
	all, err := list()
	if err != nil {
		return nil, err
	}
	ids := make([]int, len(all))
	unknown := []int{}
	r.mu.Lock()
	for i, name := range all {
		if name.Year != year {
			continue
		}
		if ids[i] = r.identified[libraryName{mediaType, name}]; ids[i] == 0 {
			unknown = append(unknown, i)
		}
	}
	r.mu.Unlock()

	// When TMDB fails, the other names would only fail too.
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	forEach(ctx, len(unknown), func(i int) {
		title, err := r.identify(ctx, libraryName{mediaType, all[unknown[i]]})
		if err != nil {
			stop()
			return
		}
		ids[unknown[i]] = title.ID
	})
	names := []media.Name{}
	for i, name := range all {
		if ids[i] == id {
			names = append(names, name)
		}
	}
	return names, nil
}

// forEach calls do with every index below count, a few at once, until the
// context ends.
func forEach(ctx context.Context, count int, do func(int)) {
	var next atomic.Int64
	var workers sync.WaitGroup
	for range min(count, identifyWorkers) {
		workers.Go(func() {
			for ctx.Err() == nil {
				i := int(next.Add(1)) - 1
				if i >= count {
					return
				}
				do(i)
			}
		})
	}
	workers.Wait()
}
