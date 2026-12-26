package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

type CatalogKey struct {
	MediaType string `json:"mediaType"`
	TMDBID    int    `json:"tmdbId"`
}

type CatalogFeatures struct {
	Genres    []int `json:"genres"`
	Keywords  []int `json:"keywords"`
	Companies []int `json:"companies"`
	Cast      []int `json:"cast"`
	Directors []int `json:"directors"`
}

type CatalogMedia struct {
	CatalogKey
	Payload       []byte
	Features      []byte
	Title         string
	OriginalTitle string
	Overview      string
	PosterPath    string
	BackdropPath  string
	ReleaseDate   string
	VoteAverage   float64
	VoteCount     int
	Popularity    float64
	UpdatedAt     string
}

// CompleteMedia is everything that the complete TMDB document of a title says.
type CompleteMedia struct {
	Catalog   CatalogMedia
	People    []Person
	Credits   []MediaCredit
	Companies []Company
	Genres    []Genre
	Keywords  []Keyword
}

// completeMediaLanguage is the language of complete documents. They include
// the translations.
const completeMediaLanguage = "en-US"

func validCatalogKey(key CatalogKey) bool {
	return (key.MediaType == "movie" || key.MediaType == "tv") && key.TMDBID > 0
}

// PutCompleteMedia stores a title of the canonical catalogue with all its
// relations, and stops considering it a candidate. The document must come from
// the TMDB detail endpoint, never from a listing.
func (s *Store) PutCompleteMedia(ctx context.Context, complete CompleteMedia) error {
	media := complete.Catalog
	if !validCatalogKey(media.CatalogKey) || len(media.Payload) == 0 || len(media.Features) == 0 {
		return fmt.Errorf("invalid complete catalog media")
	}
	tx, err := s.beginWrite(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `INSERT INTO catalog_media(media_type,tmdb_id,payload,features,title,original_title,overview,poster_path,backdrop_path,release_date,vote_average,vote_count,popularity,updated_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(media_type,tmdb_id) DO UPDATE SET payload=excluded.payload,features=excluded.features,title=excluded.title,original_title=excluded.original_title,overview=excluded.overview,poster_path=excluded.poster_path,backdrop_path=excluded.backdrop_path,release_date=excluded.release_date,vote_average=excluded.vote_average,vote_count=excluded.vote_count,popularity=excluded.popularity,updated_at=excluded.updated_at`,
		media.MediaType, media.TMDBID, media.Payload, media.Features, media.Title, media.OriginalTitle, media.Overview, media.PosterPath, media.BackdropPath, media.ReleaseDate, media.VoteAverage, media.VoteCount, media.Popularity, now()); err != nil {
		return err
	}
	if err = replaceCatalogTitleAliases(ctx, tx.Tx, media.MediaType, media.TMDBID, "catalog", "", mediaTitleAliases(media.MediaType, "", media.Payload, media.Title, media.OriginalTitle)); err != nil {
		return err
	}
	if err = replaceGenres(ctx, tx.Tx, media.CatalogKey, completeMediaLanguage, complete.Genres); err != nil {
		return err
	}
	if err = replaceKeywords(ctx, tx.Tx, media.CatalogKey, complete.Keywords); err != nil {
		return err
	}
	if err = replaceCompanies(ctx, tx.Tx, media.CatalogKey, complete.Companies); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM media_credits WHERE media_type=? AND media_tmdb_id=?", media.MediaType, media.TMDBID); err != nil {
		return err
	}
	if err = insertCredits(ctx, tx.Tx, media.CatalogKey, complete.People, complete.Credits); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM recommendation_candidates WHERE media_type=? AND tmdb_id=?", media.MediaType, media.TMDBID); err != nil {
		return err
	}
	return tx.Commit()
}

func scanCatalogMedia(row scanner) (CatalogMedia, error) {
	var media CatalogMedia
	err := row.Scan(&media.MediaType, &media.TMDBID, &media.Payload, &media.Features, &media.Title, &media.OriginalTitle, &media.Overview, &media.PosterPath, &media.BackdropPath, &media.ReleaseDate, &media.VoteAverage, &media.VoteCount, &media.Popularity, &media.UpdatedAt)
	return media, err
}

const catalogMediaColumns = `media_type,tmdb_id,payload,features,title,original_title,overview,poster_path,backdrop_path,release_date,vote_average,vote_count,popularity,updated_at`

func (s *Store) CatalogMediaByKey(ctx context.Context, key CatalogKey) (CatalogMedia, error) {
	return scanCatalogMedia(s.db.QueryRowContext(ctx, "SELECT "+catalogMediaColumns+" FROM catalog_media WHERE media_type=? AND tmdb_id=?", key.MediaType, key.TMDBID))
}

func (s *Store) CatalogMediaCount(ctx context.Context) (int, error) {
	var count int
	err := s.db.QueryRowContext(ctx, "SELECT count(*) FROM catalog_media").Scan(&count)
	return count, err
}

func (s *Store) MissingCatalogKeys(ctx context.Context, keys []CatalogKey) ([]CatalogKey, error) {
	missing := make([]CatalogKey, 0, len(keys))
	seen := map[CatalogKey]bool{}
	for _, key := range keys {
		if !validCatalogKey(key) || seen[key] {
			continue
		}
		seen[key] = true
		var exists int
		err := s.db.QueryRowContext(ctx, "SELECT 1 FROM catalog_media WHERE media_type=? AND tmdb_id=?", key.MediaType, key.TMDBID).Scan(&exists)
		if errors.Is(err, sql.ErrNoRows) {
			missing = append(missing, key)
			continue
		}
		if err != nil {
			return nil, err
		}
	}
	return missing, nil
}
