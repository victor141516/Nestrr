package server

import (
	"errors"
	"net/http"
	"slices"

	"github.com/go-chi/chi/v5"

	"github.com/victor141516/Nestrr/internal/progress"
	"github.com/victor141516/Nestrr/internal/store"
)

func (s *Server) listProgress(w http.ResponseWriter, r *http.Request) {
	items, err := s.progress.List(r.Context(), sessionOf(r).User.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	jsonResponse(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) getProgress(w http.ResponseWriter, r *http.Request) {
	id, ok := mediaIDParam(w, r)
	if !ok {
		return
	}
	kind := chi.URLParam(r, "kind")
	item, err := s.Store.GetProgress(r.Context(), sessionOf(r).User.ID, kind, id)
	if errors.Is(err, store.ErrNotFound) {
		jsonResponse(w, http.StatusOK, map[string]any{"mediaType": kind, "tmdbId": id, "positionSeconds": 0, "resumeSeconds": 0, "watched": false})
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	jsonResponse(w, http.StatusOK, item)
}

func (s *Server) setWatched(w http.ResponseWriter, r *http.Request) {
	id, ok := mediaIDParam(w, r)
	if !ok {
		return
	}
	var in struct {
		Watched       bool                `json:"watched"`
		ShowTMDBID    int                 `json:"showTmdbId"`
		SeasonNumber  int                 `json:"seasonNumber"`
		EpisodeNumber int                 `json:"episodeNumber"`
		Item          store.MediaListItem `json:"item"`
	}
	if !decode(w, r, &in) {
		return
	}
	user := sessionOf(r).User
	switch kind := chi.URLParam(r, "kind"); kind {
	case "episode":
		episode := progress.Episode{TMDBID: id, ShowTMDBID: in.ShowTMDBID, SeasonNumber: in.SeasonNumber, EpisodeNumber: in.EpisodeNumber}
		updated, err := s.progress.SetEpisodesWatched(r.Context(), user, []progress.Episode{episode}, in.Watched)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		jsonResponse(w, http.StatusOK, updated[0])
	case "movie", "tv":
		in.Item.MediaType, in.Item.TMDBID = kind, id
		if err := s.progress.SetTitleWatched(r.Context(), user, in.Item, in.Watched); err != nil {
			s.fail(w, r, err)
			return
		}
		jsonResponse(w, http.StatusOK, map[string]any{"watched": in.Watched})
	default:
		problem(w, http.StatusBadRequest, "invalid_item", "Only movies, series, and episodes can be marked watched.")
	}
}

func (s *Server) setEpisodesWatched(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Watched  bool               `json:"watched"`
		Episodes []progress.Episode `json:"episodes"`
	}
	if !decode(w, r, &in) {
		return
	}
	if len(in.Episodes) == 0 || len(in.Episodes) > 500 {
		problem(w, http.StatusBadRequest, "invalid_episodes", "Between 1 and 500 episodes are required.")
		return
	}
	if slices.ContainsFunc(in.Episodes, func(episode progress.Episode) bool { return episode.TMDBID <= 0 }) {
		problem(w, http.StatusBadRequest, "invalid_episode", "Every episode needs a catalog identifier.")
		return
	}
	items, err := s.progress.SetEpisodesWatched(r.Context(), sessionOf(r).User, in.Episodes, in.Watched)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	jsonResponse(w, http.StatusOK, map[string]any{"items": items})
}
