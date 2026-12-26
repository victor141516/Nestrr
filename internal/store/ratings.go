package store

import "context"

type ExternalRating struct {
	MediaType           string `json:"mediaType"`
	TMDBID              int    `json:"tmdbId"`
	RottenTomatoesScore int    `json:"rottenTomatoesScore,omitempty"`
	Found               bool   `json:"found"`
	Provider            string `json:"provider,omitempty"`
	FetchedAt           string `json:"fetchedAt"`
}

func (s *Store) PutExternalRating(ctx context.Context, rating ExternalRating) error {
	fetchedAt := rating.FetchedAt
	if fetchedAt == "" {
		fetchedAt = now()
	}
	_, err := s.exec(ctx, `INSERT INTO external_ratings(media_type,tmdb_id,rotten_tomatoes_score,found,provider,fetched_at)
		VALUES(?,?,?,?,?,?) ON CONFLICT(media_type,tmdb_id) DO UPDATE SET
		rotten_tomatoes_score=excluded.rotten_tomatoes_score,found=excluded.found,
		provider=excluded.provider,fetched_at=excluded.fetched_at`, rating.MediaType, rating.TMDBID,
		rating.RottenTomatoesScore, rating.Found, rating.Provider, fetchedAt)
	return err
}

func (s *Store) GetExternalRating(ctx context.Context, mediaType string, tmdbID int) (ExternalRating, error) {
	var rating ExternalRating
	var found int
	err := s.DB.QueryRowContext(ctx, `SELECT media_type,tmdb_id,rotten_tomatoes_score,found,provider,fetched_at
		FROM external_ratings WHERE media_type=? AND tmdb_id=?`, mediaType, tmdbID).Scan(
		&rating.MediaType, &rating.TMDBID, &rating.RottenTomatoesScore, &found, &rating.Provider, &rating.FetchedAt)
	rating.Found = found != 0
	return rating, err
}
