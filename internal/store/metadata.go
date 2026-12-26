package store

import (
	"context"
	"slices"
)

// MetadataDocument is a persisted, shared localized TMDB document. The store keeps
// the payload opaque; interpretation belongs to the server feature that owns
// the lookup.
type MetadataDocument struct {
	MediaType string
	TMDBID    int
	Language  string
	Payload   []byte
}

// Seasons and episodes have no table of their own. Their documents are stored
// under a number that combines the show with their position in it.
func SeasonMetadataID(show, season int) int { return show*1000 + season }

func EpisodeMetadataID(show, season, episode int) int {
	return show*1_000_000 + season*1000 + episode
}

// SeasonOfMetadataID is the inverse of SeasonMetadataID.
func SeasonOfMetadataID(id int) (show, season int) { return id / 1000, id % 1000 }

// ShowOfEpisodeMetadataID is the inverse of EpisodeMetadataID, or false when
// the document was stored under another number.
func ShowOfEpisodeMetadataID(id, season, episode int) (show int, ok bool) {
	show = (id - EpisodeMetadataID(0, season, episode)) / 1_000_000
	return show, show > 0 && EpisodeMetadataID(show, season, episode) == id
}

func (s *Store) ClearMetadata(ctx context.Context) error {
	tx, err := s.beginWrite(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "DELETE FROM metadata"); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM catalog_media_titles WHERE source='metadata'"); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM catalog_media_titles_fts WHERE source='metadata'"); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) PutMetadata(ctx context.Context, kind string, id int, language string, payload []byte) error {
	language = NormalizeLanguage(language)
	tx, err := s.beginWrite(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "INSERT INTO metadata(media_type,tmdb_id,language,payload,updated_at) VALUES(?,?,?,?,?) ON CONFLICT(media_type,tmdb_id,language) DO UPDATE SET payload=excluded.payload,updated_at=excluded.updated_at", kind, id, language, payload, now()); err != nil {
		return err
	}
	if kind == "movie" || kind == "tv" {
		if err = replaceCatalogTitleAliases(ctx, tx.Tx, kind, id, "metadata", language, mediaTitleAliases(kind, language, payload, "", "")); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) GetMetadata(ctx context.Context, kind string, id int, language string) ([]byte, error) {
	var b []byte
	err := s.DB.QueryRowContext(ctx, "SELECT payload FROM metadata WHERE media_type=? AND tmdb_id=? AND language=?", kind, id, NormalizeLanguage(language)).Scan(&b)
	return b, err
}

// LatestMetadata returns the newest document in any language.
func (s *Store) LatestMetadata(ctx context.Context, kind string, id int) ([]byte, error) {
	var payload []byte
	err := s.DB.QueryRowContext(ctx, "SELECT payload FROM metadata WHERE media_type=? AND tmdb_id=? ORDER BY updated_at DESC LIMIT 1", kind, id).Scan(&payload)
	return payload, err
}

// MediaMetadata returns the documents of movies and shows in some languages.
func (s *Store) MediaMetadata(ctx context.Context, languages ...string) ([]MetadataDocument, error) {
	args := make([]any, len(languages))
	for i, language := range languages {
		args[i] = NormalizeLanguage(language)
	}
	return s.metadataDocuments(ctx, "media_type IN ('movie','tv') AND language IN ("+placeholders(len(languages))+") ORDER BY updated_at DESC", args...)
}

// MetadataByKeys returns the documents that exist in one language.
func (s *Store) MetadataByKeys(ctx context.Context, language string, keys []CatalogKey) (map[CatalogKey][]byte, error) {
	found := make(map[CatalogKey][]byte, len(keys))
	for mediaType, ids := range groupByType(keys) {
		for chunk := range slices.Chunk(ids, maxListedIDs) {
			args := append([]any{mediaType, NormalizeLanguage(language)}, anySlice(chunk)...)
			documents, err := s.metadataDocuments(ctx, "media_type=? AND language=? AND tmdb_id IN ("+placeholders(len(chunk))+")", args...)
			if err != nil {
				return nil, err
			}
			for _, document := range documents {
				found[CatalogKey{MediaType: document.MediaType, TMDBID: document.TMDBID}] = document.Payload
			}
		}
	}
	return found, nil
}

// SeasonMetadata returns the documents of the seasons of a show in every
// language, newest first.
func (s *Store) SeasonMetadata(ctx context.Context, showID int) ([]MetadataDocument, error) {
	return s.metadataDocuments(ctx, "media_type='season' AND tmdb_id>=? AND tmdb_id<? ORDER BY updated_at DESC", SeasonMetadataID(showID, 0), SeasonMetadataID(showID+1, 0))
}

// EpisodeSources returns every document that names episodes.
func (s *Store) EpisodeSources(ctx context.Context) ([]MetadataDocument, error) {
	return s.metadataDocuments(ctx, "media_type IN ('season','episode') ORDER BY CASE media_type WHEN 'season' THEN 0 ELSE 1 END")
}

func (s *Store) metadataDocuments(ctx context.Context, where string, args ...any) ([]MetadataDocument, error) {
	rows, err := s.DB.QueryContext(ctx, "SELECT media_type,tmdb_id,language,payload FROM metadata WHERE "+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	documents := []MetadataDocument{}
	for rows.Next() {
		var document MetadataDocument
		if err := rows.Scan(&document.MediaType, &document.TMDBID, &document.Language, &document.Payload); err != nil {
			return nil, err
		}
		documents = append(documents, document)
	}
	return documents, rows.Err()
}
