package server

import (
	"errors"
	"net/http"

	"github.com/victor141516/Nestrr/internal/availability"
	"github.com/victor141516/Nestrr/internal/plarr"
	"github.com/victor141516/Nestrr/internal/progress"
)

type playbackGrantOutput struct {
	PlayerURL           string `json:"playerUrl"`
	OriginalDownloadURL string `json:"originalDownloadUrl"`
	PlaybackToken       string `json:"playbackToken,omitempty"`
}

// playable finds the file that a request wants to play, or answers that there
// is none.
func (s *Server) playable(w http.ResponseWriter, r *http.Request) (mediaID string, ok bool) {
	w.Header().Set("Cache-Control", "no-store")
	var in availability.Input
	if !decode(w, r, &in) {
		return "", false
	}
	found := s.availability.Resolve(r.Context(), 0, in)
	if !found.Playable() {
		problem(w, http.StatusNotFound, "media_unavailable", "The requested media is not available for playback.")
		return "", false
	}
	return plarr.MediaID(found.RelativePath), true
}

func (s *Server) playbackGrant(w http.ResponseWriter, r *http.Request) {
	mediaID, ok := s.playable(w, r)
	if !ok {
		return
	}
	token, err := s.plarr.Grant(r.Context(), mediaID)
	if err != nil {
		s.fail(w, r, err,
			on(plarr.ErrUnreachable, http.StatusBadGateway, "plarr_unavailable", "Playback authorization is unavailable."),
			on(plarr.ErrRejected, http.StatusBadGateway, "plarr_grant_failed", "Playback authorization could not be created."),
			on(plarr.ErrInvalidResponse, http.StatusBadGateway, "plarr_grant_invalid", "Playback authorization returned an invalid response."))
		return
	}
	jsonResponse(w, http.StatusCreated, playbackGrantOutput{PlayerURL: s.plarr.PlayerURL(mediaID), OriginalDownloadURL: s.plarr.DownloadURL(mediaID, token), PlaybackToken: token})
}

func (s *Server) createPlaybackRoom(w http.ResponseWriter, r *http.Request) {
	mediaID, ok := s.playable(w, r)
	if !ok {
		return
	}
	room, err := s.plarr.CreateRoom(r.Context(), mediaID)
	if err != nil {
		s.fail(w, r, err,
			on(plarr.ErrUnreachable, http.StatusBadGateway, "plarr_unavailable", "Watch party creation is unavailable."),
			on(plarr.ErrRejected, http.StatusBadGateway, "plarr_room_failed", "The watch party could not be created."),
			on(plarr.ErrInvalidResponse, http.StatusBadGateway, "plarr_room_invalid", "The watch party response is invalid."))
		return
	}
	jsonResponse(w, http.StatusCreated, room)
}

// playbackEvent is a message of the player, completed by the client with the
// title it belongs to.
type playbackEvent struct {
	Source           string  `json:"source"`
	Version          int     `json:"version"`
	EventID          string  `json:"eventId"`
	SessionID        string  `json:"sessionId"`
	Type             string  `json:"type"`
	MediaPath        string  `json:"mediaPath"`
	MediaType        string  `json:"mediaType"`
	TMDBID           int     `json:"tmdbId"`
	ShowTMDBID       int     `json:"showTmdbId"`
	SeasonNumber     int     `json:"seasonNumber"`
	EpisodeNumber    int     `json:"episodeNumber"`
	PositionSeconds  float64 `json:"positionSeconds"`
	DurationSeconds  float64 `json:"durationSeconds"`
	Paused           bool    `json:"paused"`
	OccurredAt       string  `json:"occurredAt"`
	AudioLanguage    string  `json:"audioLanguage"`
	AudioTitle       string  `json:"audioTitle"`
	SubtitleLanguage string  `json:"subtitleLanguage"`
	SubtitleTitle    string  `json:"subtitleTitle"`
	SubtitlesEnabled bool    `json:"subtitlesEnabled"`
	Qualified        bool    `json:"qualified"`
}

var playbackEventTypes = map[string]bool{
	"ready": true, "opened": true, "play": true, "pause": true, "seek": true, "heartbeat": true, "ended": true, "closed": true, "page-hidden": true,
	"audio-track-changed": true, "subtitle-track-changed": true, "subtitles-enabled": true, "subtitles-disabled": true,
	"automatic-rendition-changed": true, "manual-quality-changed": true, "next-requested": true, "previous-requested": true, "playback-error": true,
}

func (s *Server) playbackEvent(w http.ResponseWriter, r *http.Request) {
	var e playbackEvent
	if !decode(w, r, &e) {
		return
	}
	if e.Source != "plarr" || e.Version != 1 || e.EventID == "" || e.SessionID == "" || e.TMDBID <= 0 || (e.MediaType != "movie" && e.MediaType != "episode") {
		problem(w, http.StatusBadRequest, "invalid_event", "Invalid Plarr event envelope.")
		return
	}
	if !playbackEventTypes[e.Type] {
		problem(w, http.StatusBadRequest, "invalid_event_type", "Unknown playback event type.")
		return
	}
	updated, err := s.progress.Record(r.Context(), sessionOf(r).User, progress.Event{
		ID: e.EventID, SessionID: e.SessionID, Qualified: e.Qualified,
		MediaType: e.MediaType, TMDBID: e.TMDBID, ShowTMDBID: e.ShowTMDBID, Season: e.SeasonNumber, Episode: e.EpisodeNumber,
		Position: e.PositionSeconds, Duration: e.DurationSeconds,
		AudioLanguage: e.AudioLanguage, AudioTitle: e.AudioTitle,
		SubtitleLanguage: e.SubtitleLanguage, SubtitleTitle: e.SubtitleTitle, SubtitlesEnabled: e.SubtitlesEnabled,
	})
	if errors.Is(err, progress.ErrDuplicateEvent) {
		jsonResponse(w, http.StatusOK, map[string]any{"duplicate": true})
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	jsonResponse(w, http.StatusOK, updated)
}

func (s *Server) playbackNavigation(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Direction string `json:"direction"`
		ShowID    int    `json:"showId"`
		ShowName  string `json:"showName"`
		Season    int    `json:"season"`
		Episode   int    `json:"episode"`
	}
	if !decode(w, r, &in) {
		return
	}
	step := map[string]int{"next": 1, "previous": -1}[in.Direction]
	if step == 0 || in.ShowID <= 0 || in.Season <= 0 || in.Episode <= 0 || in.ShowName == "" {
		problem(w, http.StatusBadRequest, "invalid_navigation", "A valid show episode and direction are required.")
		return
	}
	user := sessionOf(r).User
	episode, found, err := s.catalog.AdjacentEpisode(r.Context(), user.Language, in.ShowID, in.Season, in.Episode, step)
	if err != nil {
		s.logger(r).Warn("adjacent episode could not be resolved", "operation", "playback.navigation", "tmdbId", in.ShowID, "error", err)
		problem(w, http.StatusBadGateway, "navigation_failed", "The adjacent episode could not be resolved.")
		return
	}
	if !found {
		jsonResponse(w, http.StatusOK, map[string]any{"endOfSeries": true})
		return
	}
	available := s.availability.Resolve(r.Context(), user.ID, availability.Input{Kind: "episode", TMDBID: episode.ID, Show: in.ShowName, ShowTMDBID: in.ShowID, Season: episode.SeasonNumber, Episode: episode.EpisodeNumber})
	jsonResponse(w, http.StatusOK, map[string]any{"item": episode, "showId": in.ShowID, "showName": in.ShowName, "availability": available})
}
