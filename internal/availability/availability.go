// Package availability finds the files of the titles in the catalogue.
package availability

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
	"sync"

	"github.com/victor141516/Nestrr/internal/catalog"
	"github.com/victor141516/Nestrr/internal/integrations"
	"github.com/victor141516/Nestrr/internal/media"
	"github.com/victor141516/Nestrr/internal/plarr"
	"github.com/victor141516/Nestrr/internal/store"
	"github.com/victor141516/Nestrr/internal/tmdb"
)

// Input identifies a title. Its names may be in the language of the user, so
// they are only used when the original ones are English.
type Input struct {
	Kind             string `json:"kind"`
	TMDBID           int    `json:"tmdbId"`
	Title            string `json:"title"`
	OriginalTitle    string `json:"originalTitle"`
	OriginalLanguage string `json:"originalLanguage"`
	Year             int    `json:"year"`
	Show             string `json:"show"`
	OriginalShow     string `json:"originalShow"`
	ShowTMDBID       int    `json:"showTmdbId"`
	Season           int    `json:"season"`
	Episode          int    `json:"episode"`
}

type Output struct {
	Input
	Available           bool                      `json:"available"`
	Path                string                    `json:"path"`
	RelativePath        string                    `json:"relativePath,omitempty"`
	PlayerURL           string                    `json:"playerUrl,omitempty"`
	OriginalDownloadURL string                    `json:"originalDownloadUrl,omitempty"`
	Error               string                    `json:"error,omitempty"`
	Torrent             *integrations.TorrentInfo `json:"torrent,omitempty"`
}

// Playable tells whether there is a single file to play.
func (o Output) Playable() bool {
	return o.Available && o.RelativePath != "" && o.Kind != "show"
}

type Resolver struct {
	Media    media.Resolver
	TMDB     *tmdb.Client
	Store    *store.Store
	Torrents *integrations.Manager
	Plarr    *plarr.Client

	mu         sync.Mutex
	identified map[libraryName]int // TMDB IDs
}

// Resolve looks for one title.
func (r *Resolver) Resolve(ctx context.Context, userID int64, in Input) Output {
	return r.resolve(ctx, r.Media, userID, in)
}

// ResolveEach looks for several titles, in order, until emit fails or the
// context ends.
func (r *Resolver) ResolveEach(ctx context.Context, userID int64, in []Input, emit func(Output) error) error {
	files := r.Media.Batch()
	for _, title := range in {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := emit(r.resolve(ctx, files, userID, title)); err != nil {
			return err
		}
	}
	return nil
}

func (r *Resolver) resolve(ctx context.Context, files media.Resolver, userID int64, in Input) Output {
	out := Output{Input: in}
	path, available, err := r.locate(ctx, files, in)
	if err != nil {
		out.Error = err.Error()
		return out
	}
	out.Available, out.Path = available, path
	// Both libraries share a parent, which is the media root of Plarr.
	if relative, err := filepath.Rel(filepath.Dir(files.MoviesRoot), path); err == nil {
		out.RelativePath = filepath.ToSlash(relative)
	}
	if out.Playable() && r.Plarr.Configured() {
		id := plarr.MediaID(out.RelativePath)
		out.PlayerURL, out.OriginalDownloadURL = r.Plarr.PlayerURL(id), r.Plarr.DownloadURL(id, "")
	}
	if !available {
		out.Torrent = r.download(ctx, userID, in)
	}
	return out
}

func (r *Resolver) locate(ctx context.Context, files media.Resolver, in Input) (string, bool, error) {
	if in.Kind != "movie" && in.Kind != "show" && in.Kind != "episode" {
		return "", false, errors.New("unsupported media kind")
	}
	name, err := r.englishName(ctx, in)
	if err != nil {
		return "", false, err
	}
	path, available, err := in.find(files, name)
	if available || err != nil || r.TMDB == nil {
		return path, available, err
	}
	// The file may have a name that TMDB has changed since, or that Chiprr did
	// not write.
	mediaType, id := in.subject()
	if id <= 0 {
		return path, false, nil
	}
	names, err := r.namesOf(ctx, files, mediaType, id, in.Year)
	if err != nil {
		return "", false, err
	}
	for _, name := range names {
		if other, available, err := in.find(files.Verbatim(), name.Title); available || err != nil {
			return other, available, err
		}
	}
	return path, false, nil
}

// find looks for the file under one name.
func (in Input) find(files media.Resolver, name string) (string, bool, error) {
	switch in.Kind {
	case "movie":
		return files.Movie(name, in.Year)
	case "show":
		return files.Show(name)
	default:
		return files.Episode(name, in.Season, in.Episode)
	}
}

// subject returns the movie or the show that gives its name to the files.
func (in Input) subject() (mediaType string, id int) {
	switch in.Kind {
	case "movie":
		return "movie", in.TMDBID
	case "show":
		return "tv", in.TMDBID
	default:
		return "tv", in.ShowTMDBID
	}
}

// download returns the most advanced torrent that the user added for a title.
func (r *Resolver) download(ctx context.Context, userID int64, in Input) *integrations.TorrentInfo {
	associations, err := r.Store.TorrentAssociations(ctx, userID, in.Kind, in.TMDBID)
	if err != nil {
		return nil
	}
	var best *integrations.TorrentInfo
	for _, association := range associations {
		torrent, found, err := r.Torrents.Torrent(ctx, association.InfoHash)
		if err == nil && found && (best == nil || torrent.Progress > best.Progress) {
			best = &torrent
		}
	}
	return best
}

// englishName returns the name under which Chiprr files a title, whatever the
// language of the user. Original names are used when they are English, and any
// other comes from the English document of TMDB, which stays cached.
func (r *Resolver) englishName(ctx context.Context, in Input) (string, error) {
	kind, id := in.subject()
	original := in.OriginalTitle
	if kind == "tv" {
		original = in.OriginalShow
	}
	if catalog.PrimaryLanguage(cmp.Or(in.OriginalLanguage, "und")) == "en" && strings.TrimSpace(original) != "" {
		return original, nil
	}
	if id <= 0 || r.TMDB == nil {
		return "", errors.New("canonical English TMDB identity is unavailable")
	}
	answer, err := r.TMDB.Get(ctx, fmt.Sprintf("/%s/%d", kind, id), url.Values{"language": {libraryLanguage}}, false)
	if err != nil {
		return "", fmt.Errorf("could not resolve canonical English TMDB name: %w", err)
	}
	var document catalog.Document
	if err = json.Unmarshal(answer.Body, &document); err != nil {
		return "", fmt.Errorf("invalid canonical English TMDB document: %w", err)
	}
	name := document.Title
	if kind == "tv" {
		name = document.Name
	}
	if strings.TrimSpace(name) == "" {
		return "", errors.New("canonical English TMDB name is empty")
	}
	return name, nil
}
