// Package progress decides what playback and the user say about how much of a
// title has been watched.
package progress

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	"github.com/victor141516/Nestrr/internal/catalog"
	"github.com/victor141516/Nestrr/internal/store"
)

// watchedShare is the part of a title after which it counts as watched.
const watchedShare = .95

// ErrDuplicateEvent reports an event that was already recorded.
var ErrDuplicateEvent = errors.New("playback event was already recorded")

type Service struct {
	Store   *store.Store
	Catalog *catalog.Service
	Log     *slog.Logger
}

// Event is what the player reports about a title.
type Event struct {
	ID, SessionID                   string
	MediaType                       string
	TMDBID, ShowTMDBID              int
	Season, Episode                 int
	Position, Duration              float64
	AudioLanguage, AudioTitle       string
	SubtitleLanguage, SubtitleTitle string
	SubtitlesEnabled                bool
	// Qualified tells that enough has been played to count as started.
	Qualified bool
}

// Record applies an event of the player.
func (s *Service) Record(ctx context.Context, user store.User, e Event) (store.Progress, error) {
	updated, err := s.Store.UpdateProgress(ctx, user.ID, e.MediaType, []int{e.TMDBID}, func(old store.Progress, exists bool) (store.Progress, bool, error) {
		if exists && old.LastEventID == e.ID {
			return old, false, ErrDuplicateEvent
		}
		return e.apply(old), true, nil
	})
	if errors.Is(err, store.ErrConflict) { // recorded for another title
		return store.Progress{}, ErrDuplicateEvent
	}
	if err != nil {
		return store.Progress{}, err
	}
	p := updated[0]
	if p.Watched && p.MediaType == "movie" {
		s.complete(ctx, user, store.CatalogKey{MediaType: "movie", TMDBID: p.TMDBID})
	} else if p.Watched {
		s.completeShow(ctx, user, p.ShowTMDBID)
	}
	return p, nil
}

func (e Event) apply(p store.Progress) store.Progress {
	now := time.Now().UTC().Format(time.RFC3339Nano)
	p.Started = p.Started || e.Qualified
	// A first visit may change the languages, but the title only becomes
	// resumable once it has really been played.
	p.PositionSeconds, p.DurationSeconds = 0, 0
	if p.Started {
		p.PositionSeconds, p.DurationSeconds = e.Position, e.Duration
		if p.StartedAt == nil {
			p.StartedAt = &now
		}
	}
	if p.DurationSeconds > 0 && p.PositionSeconds/p.DurationSeconds >= watchedShare {
		p.Watched = true
	}
	if p.Watched && p.WatchedAt == nil {
		p.WatchedAt = &now
	}
	p.ShowTMDBID = cmp.Or(max(e.ShowTMDBID, 0), p.ShowTMDBID)
	p.SeasonNumber = cmp.Or(max(e.Season, 0), p.SeasonNumber)
	p.EpisodeNumber = cmp.Or(max(e.Episode, 0), p.EpisodeNumber)
	p.AudioLanguage, p.AudioTitle = cmp.Or(e.AudioLanguage, p.AudioLanguage), cmp.Or(e.AudioTitle, p.AudioTitle)
	p.SubtitleLanguage, p.SubtitleTitle = cmp.Or(e.SubtitleLanguage, p.SubtitleLanguage), cmp.Or(e.SubtitleTitle, p.SubtitleTitle)
	p.SubtitlesEnabled = e.SubtitlesEnabled
	p.LastEventID, p.LastSessionID = e.ID, e.SessionID
	return p
}

// Episode identifies an episode that the user marks.
type Episode struct {
	TMDBID, ShowTMDBID, SeasonNumber, EpisodeNumber int
}

// SetEpisodesWatched marks episodes as watched or not, all or none of them.
func (s *Service) SetEpisodesWatched(ctx context.Context, user store.User, episodes []Episode, watched bool) ([]store.Progress, error) {
	ids := make([]int, len(episodes))
	byID := make(map[int]Episode, len(episodes))
	for i, episode := range episodes {
		ids[i], byID[episode.TMDBID] = episode.TMDBID, episode
	}
	updated, err := s.Store.UpdateProgress(ctx, user.ID, "episode", ids, func(p store.Progress, exists bool) (store.Progress, bool, error) {
		if !watched {
			p.Watched, p.WatchedAt = false, nil
			return p, exists, nil
		}
		episode := byID[p.TMDBID]
		p.ShowTMDBID = cmp.Or(episode.ShowTMDBID, p.ShowTMDBID)
		p.SeasonNumber = cmp.Or(episode.SeasonNumber, p.SeasonNumber)
		p.EpisodeNumber = cmp.Or(episode.EpisodeNumber, p.EpisodeNumber)
		if p.DurationSeconds > 0 {
			p.PositionSeconds = p.DurationSeconds
		}
		now := time.Now().UTC().Format(time.RFC3339Nano)
		p.Started, p.Watched = true, true
		p.StartedAt, p.WatchedAt = cmp.Or(p.StartedAt, &now), cmp.Or(p.WatchedAt, &now)
		return p, true, nil
	})
	if err != nil || !watched {
		return updated, err
	}
	shows := map[int]bool{}
	for _, p := range updated {
		if !shows[p.ShowTMDBID] {
			shows[p.ShowTMDBID] = true
			s.completeShow(ctx, user, p.ShowTMDBID)
		}
	}
	return updated, nil
}

// SetTitleWatched puts a movie or a show on the list of watched titles, or
// takes it off. It does not change how much of it has been played.
func (s *Service) SetTitleWatched(ctx context.Context, user store.User, item store.MediaListItem, watched bool) error {
	if item.Title == "" {
		item, _ = s.Catalog.Snapshot(ctx, user.Language, store.CatalogKey{MediaType: item.MediaType, TMDBID: item.TMDBID})
	}
	return s.Store.SetSystemListMembership(ctx, user.ID, "watched", item, watched)
}

// complete moves a title from the list of pending ones to that of watched. The
// progress is already stored, so a failure does not concern the caller.
func (s *Service) complete(ctx context.Context, user store.User, title store.CatalogKey) {
	item, _ := s.Catalog.Snapshot(ctx, user.Language, title)
	err := errors.Join(
		s.Store.SetSystemListMembership(ctx, user.ID, "watched", item, true),
		s.Store.SetSystemListMembership(ctx, user.ID, "watch-later", item, false),
	)
	if err != nil {
		s.Log.Warn("completed title could not be moved between lists", "operation", "progress.complete", "mediaType", title.MediaType, "tmdbId", title.TMDBID, "error", err)
	}
}

func (s *Service) completeShow(ctx context.Context, user store.User, showID int) {
	watched, err := s.showWatched(ctx, user.ID, showID)
	if err != nil {
		s.Log.Warn("show completion could not be determined", "operation", "progress.complete", "tmdbId", showID, "error", err)
	}
	if watched {
		s.complete(ctx, user, store.CatalogKey{MediaType: "tv", TMDBID: showID})
	}
}

// showWatched tells whether the user has watched every released episode of a
// show, including its specials. It is only certain when the episodes of every
// season are known, so a show that has been looked at partially is not
// complete.
func (s *Service) showWatched(ctx context.Context, userID int64, showID int) (bool, error) {
	if showID <= 0 {
		return false, nil
	}
	show, err := s.Store.LatestMetadata(ctx, "tv", showID)
	if errors.Is(err, store.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	seasons, err := catalog.SeasonNumbers(show)
	if err != nil || len(seasons) == 0 {
		return false, err
	}
	documents, err := s.Store.SeasonMetadata(ctx, showID)
	if err != nil {
		return false, err
	}
	released, known := releasedEpisodes(documents)
	for _, season := range seasons {
		if !known[season] {
			return false, nil
		}
	}
	watched, err := s.Store.WatchedEpisodeIDs(ctx, userID, showID)
	if err != nil {
		return false, err
	}
	for _, episode := range released {
		if !watched[episode] {
			return false, nil
		}
	}
	return len(released) > 0, nil
}

// releasedEpisodes reads the newest document of each season.
func releasedEpisodes(documents []store.MetadataDocument) (episodes []int, seasons map[int]bool) {
	today := time.Now().UTC().Format(time.DateOnly)
	seasons = map[int]bool{}
	for _, document := range documents {
		_, number := store.SeasonOfMetadataID(document.TMDBID)
		var season struct {
			Episodes []struct {
				ID      int    `json:"id"`
				AirDate string `json:"air_date"`
			} `json:"episodes"`
		}
		if seasons[number] || json.Unmarshal(document.Payload, &season) != nil {
			continue
		}
		seasons[number] = true
		for _, episode := range season.Episodes {
			if episode.ID > 0 && episode.AirDate <= today {
				episodes = append(episodes, episode.ID)
			}
		}
	}
	return episodes, seasons
}
