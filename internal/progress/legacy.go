package progress

import (
	"context"
	"encoding/json"
	"slices"

	"github.com/victor141516/Nestrr/internal/store"
)

// List returns what the user has started or watched, latest first.
func (s *Service) List(ctx context.Context, userID int64) ([]store.Progress, error) {
	items, err := s.Store.ListProgress(ctx, userID)
	if err != nil {
		return nil, err
	}
	isLegacy := func(p store.Progress) bool { return p.MediaType == "episode" && p.ShowTMDBID == 0 }
	if !slices.ContainsFunc(items, isLegacy) {
		return items, nil
	}
	places, err := s.episodePlaces(ctx)
	if err != nil {
		return nil, err
	}
	for i := range items {
		place, ok := places[items[i].TMDBID]
		if !isLegacy(items[i]) || !ok {
			continue
		}
		items[i].ShowTMDBID, items[i].SeasonNumber, items[i].EpisodeNumber = place.show, place.season, place.episode
		if err := s.Store.SetEpisodeContext(ctx, userID, items[i].TMDBID, place.show, place.season, place.episode); err != nil {
			s.Log.Warn("episode context could not be stored", "operation", "progress.legacy", "tmdbId", items[i].TMDBID, "error", err)
		}
	}
	return items, nil
}

type episodePlace struct{ show, season, episode int }

// episodePlaces locates every known episode. The first versions of Nestrr did
// not record the show of an episode with its progress, but its document was
// stored when it was opened.
func (s *Service) episodePlaces(ctx context.Context) (map[int]episodePlace, error) {
	documents, err := s.Store.EpisodeSources(ctx)
	places := map[int]episodePlace{}
	for _, document := range documents {
		var source struct {
			ID            int `json:"id"`
			SeasonNumber  int `json:"season_number"`
			EpisodeNumber int `json:"episode_number"`
			Episodes      []struct {
				ID            int `json:"id"`
				EpisodeNumber int `json:"episode_number"`
			} `json:"episodes"`
		}
		if json.Unmarshal(document.Payload, &source) != nil || source.SeasonNumber <= 0 {
			continue
		}
		if document.MediaType == "season" {
			show, season := store.SeasonOfMetadataID(document.TMDBID)
			if season != source.SeasonNumber {
				continue
			}
			for _, episode := range source.Episodes {
				places[episode.ID] = episodePlace{show, season, episode.EpisodeNumber}
			}
			continue
		}
		show, ok := store.ShowOfEpisodeMetadataID(document.TMDBID, source.SeasonNumber, source.EpisodeNumber)
		if _, known := places[source.ID]; ok && !known && source.EpisodeNumber > 0 {
			places[source.ID] = episodePlace{show, source.SeasonNumber, source.EpisodeNumber}
		}
	}
	return places, err
}
