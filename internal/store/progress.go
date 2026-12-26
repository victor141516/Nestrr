package store

import (
	"context"
	"database/sql"
	"errors"
)

type Progress struct {
	MediaType        string  `json:"mediaType"`
	TMDBID           int     `json:"tmdbId"`
	ShowTMDBID       int     `json:"showTmdbId,omitempty"`
	SeasonNumber     int     `json:"seasonNumber,omitempty"`
	EpisodeNumber    int     `json:"episodeNumber,omitempty"`
	PositionSeconds  float64 `json:"positionSeconds"`
	DurationSeconds  float64 `json:"durationSeconds"`
	Watched          bool    `json:"watched"`
	Started          bool    `json:"started"`
	StartedAt        *string `json:"startedAt,omitempty"`
	WatchedAt        *string `json:"watchedAt,omitempty"`
	AudioLanguage    string  `json:"audioLanguage,omitempty"`
	AudioTitle       string  `json:"audioTitle,omitempty"`
	SubtitleLanguage string  `json:"subtitleLanguage,omitempty"`
	SubtitleTitle    string  `json:"subtitleTitle,omitempty"`
	SubtitlesEnabled bool    `json:"subtitlesEnabled"`
	LastEventID      string  `json:"lastEventId,omitempty"`
	LastSessionID    string  `json:"lastSessionId,omitempty"`
	UpdatedAt        string  `json:"updatedAt"`
	ResumeSeconds    float64 `json:"resumeSeconds"`
}

// resumeRewind is how far before the last position playback resumes.
const resumeRewind = 5

const progressColumns = "media_type,tmdb_id,show_tmdb_id,season_number,episode_number,position_seconds,duration_seconds,watched,watched_at,audio_language,audio_title,subtitle_language,subtitle_title,subtitles_enabled,last_event_id,last_session_id,updated_at,started,started_at"

func scanProgress(row scanner) (Progress, error) {
	var p Progress
	var watchedAt, startedAt, audioLanguage, audioTitle, subtitleLanguage, subtitleTitle, eventID, sessionID sql.NullString
	err := row.Scan(&p.MediaType, &p.TMDBID, &p.ShowTMDBID, &p.SeasonNumber, &p.EpisodeNumber, &p.PositionSeconds, &p.DurationSeconds, &p.Watched, &watchedAt, &audioLanguage, &audioTitle, &subtitleLanguage, &subtitleTitle, &p.SubtitlesEnabled, &eventID, &sessionID, &p.UpdatedAt, &p.Started, &startedAt)
	p.AudioLanguage, p.AudioTitle = audioLanguage.String, audioTitle.String
	p.SubtitleLanguage, p.SubtitleTitle = subtitleLanguage.String, subtitleTitle.String
	p.LastEventID, p.LastSessionID = eventID.String, sessionID.String
	if watchedAt.Valid {
		p.WatchedAt = &watchedAt.String
	}
	if startedAt.Valid {
		p.StartedAt = &startedAt.String
	}
	p.ResumeSeconds = max(0, p.PositionSeconds-resumeRewind)
	return p, err
}

func (s *Store) GetProgress(ctx context.Context, userID int64, kind string, id int) (Progress, error) {
	return scanProgress(s.DB.QueryRowContext(ctx, "SELECT "+progressColumns+" FROM progress WHERE user_id=? AND media_type=? AND tmdb_id=?", userID, kind, id))
}

// ListProgress returns what the user has started or watched, latest first.
func (s *Store) ListProgress(ctx context.Context, userID int64) ([]Progress, error) {
	rows, err := s.DB.QueryContext(ctx, "SELECT "+progressColumns+" FROM progress WHERE user_id=? AND (started=1 OR watched=1) ORDER BY updated_at DESC", userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Progress{}
	for rows.Next() {
		p, err := scanProgress(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// WatchedEpisodeIDs returns the episodes of a show that the user has watched.
func (s *Store) WatchedEpisodeIDs(ctx context.Context, userID int64, showID int) (map[int]bool, error) {
	ids, err := s.queryIDs(ctx, "SELECT tmdb_id FROM progress WHERE user_id=? AND media_type='episode' AND show_tmdb_id=? AND watched=1", userID, showID)
	watched := make(map[int]bool, len(ids))
	for _, id := range ids {
		watched[id] = true
	}
	return watched, err
}

// UpdateProgress changes the progress of several titles as a whole. The change
// is computed while nobody else can write, so two events that arrive together
// cannot undo each other. apply receives an empty row with exists=false for a
// title without progress, and nothing is stored when it returns false.
func (s *Store) UpdateProgress(ctx context.Context, userID int64, kind string, ids []int, apply func(old Progress, exists bool) (next Progress, save bool, err error)) ([]Progress, error) {
	tx, err := s.beginWrite(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	updated := make([]Progress, 0, len(ids))
	for _, id := range ids {
		old, err := scanProgress(tx.QueryRowContext(ctx, "SELECT "+progressColumns+" FROM progress WHERE user_id=? AND media_type=? AND tmdb_id=?", userID, kind, id))
		exists := err == nil
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		old.MediaType, old.TMDBID = kind, id
		next, save, err := apply(old, exists)
		if err != nil {
			return nil, err
		}
		if save {
			next.UpdatedAt = now()
			if err = putProgress(ctx, tx.Tx, userID, next); err != nil {
				return nil, conflict(err)
			}
		}
		next.ResumeSeconds = max(0, next.PositionSeconds-resumeRewind)
		updated = append(updated, next)
	}
	return updated, tx.Commit()
}

func putProgress(ctx context.Context, tx *sql.Tx, userID int64, p Progress) error {
	_, err := tx.ExecContext(ctx, "INSERT INTO progress(user_id,"+progressColumns+`) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(user_id,media_type,tmdb_id) DO UPDATE SET
		show_tmdb_id=excluded.show_tmdb_id,season_number=excluded.season_number,episode_number=excluded.episode_number,
		position_seconds=excluded.position_seconds,duration_seconds=excluded.duration_seconds,
		watched=excluded.watched,watched_at=excluded.watched_at,
		audio_language=excluded.audio_language,audio_title=excluded.audio_title,
		subtitle_language=excluded.subtitle_language,subtitle_title=excluded.subtitle_title,subtitles_enabled=excluded.subtitles_enabled,
		last_event_id=excluded.last_event_id,last_session_id=excluded.last_session_id,
		updated_at=excluded.updated_at,started=excluded.started,started_at=excluded.started_at`,
		userID, p.MediaType, p.TMDBID, p.ShowTMDBID, p.SeasonNumber, p.EpisodeNumber, p.PositionSeconds, p.DurationSeconds, p.Watched, p.WatchedAt,
		nullable(p.AudioLanguage), nullable(p.AudioTitle), nullable(p.SubtitleLanguage), nullable(p.SubtitleTitle), p.SubtitlesEnabled,
		nullable(p.LastEventID), nullable(p.LastSessionID), p.UpdatedAt, p.Started, p.StartedAt)
	return err
}

// SetEpisodeContext records the show an episode belongs to.
func (s *Store) SetEpisodeContext(ctx context.Context, userID int64, episodeID, showID, season, episode int) error {
	_, err := s.exec(ctx, "UPDATE progress SET show_tmdb_id=?,season_number=?,episode_number=? WHERE user_id=? AND media_type='episode' AND tmdb_id=?", showID, season, episode, userID, episodeID)
	return err
}
