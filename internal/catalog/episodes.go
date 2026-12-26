package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
)

type Episode struct {
	ID            int    `json:"id"`
	Name          string `json:"name"`
	SeasonNumber  int    `json:"season_number"`
	EpisodeNumber int    `json:"episode_number"`
	Overview      string `json:"overview"`
	StillPath     string `json:"still_path"`
}

// AdjacentEpisode returns the episode after the given one, or before it with
// step -1. It reports false at either end of the show.
func (s *Service) AdjacentEpisode(ctx context.Context, language string, showID, season, episode, step int) (Episode, bool, error) {
	episodes, err := s.episodes(ctx, language, showID, season)
	if err != nil {
		return Episode{}, false, err
	}
	current := slices.IndexFunc(episodes, func(e Episode) bool { return e.EpisodeNumber == episode })
	if target := current + step; current >= 0 && target >= 0 && target < len(episodes) {
		return withSeason(episodes[target], season), true, nil
	}
	// Seasons may be announced without episodes, so look past a few of them.
	for range 100 {
		season += step
		if season <= 0 {
			break
		}
		episodes, err := s.episodes(ctx, language, showID, season)
		if errors.Is(err, errNoSeason) {
			break
		}
		if err != nil {
			return Episode{}, false, err
		}
		if len(episodes) > 0 {
			target := 0
			if step < 0 {
				target = len(episodes) - 1
			}
			return withSeason(episodes[target], season), true, nil
		}
	}
	return Episode{}, false, nil
}

func withSeason(episode Episode, season int) Episode {
	episode.SeasonNumber = season
	return episode
}

var errNoSeason = errors.New("the show has no such season")

func (s *Service) episodes(ctx context.Context, language string, showID, season int) ([]Episode, error) {
	answer, err := s.season(ctx, showID, season, language, false)
	if answer.Status == http.StatusNotFound {
		return nil, errNoSeason
	}
	if err != nil {
		return nil, err
	}
	var document struct {
		Episodes []Episode `json:"episodes"`
	}
	err = json.Unmarshal(answer.Body, &document)
	return document.Episodes, err
}
