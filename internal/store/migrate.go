package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
)

func (s *Store) migrate() error {
	if _, err := s.db.Exec(schema); err != nil {
		return err
	}
	if err := s.migrateSharedMetadata(); err != nil {
		return err
	}
	if err := s.ensureColumn("users", "accent_color", "TEXT NOT NULL DEFAULT '#ff624f'"); err != nil {
		return err
	}
	if err := s.ensureColumn("media_list_items", "overview", "TEXT NOT NULL DEFAULT ''"); err != nil {
		return err
	}
	// Playback context was added after the first releases. Keep migration
	// idempotent so existing installations gain the columns without replacing
	// their database.
	for _, column := range []struct {
		name       string
		definition string
	}{
		{"show_tmdb_id", "INTEGER NOT NULL DEFAULT 0"},
		{"season_number", "INTEGER NOT NULL DEFAULT 0"},
		{"episode_number", "INTEGER NOT NULL DEFAULT 0"},
		{"started", "INTEGER NOT NULL DEFAULT 0"},
		{"started_at", "TEXT"},
	} {
		if err := s.ensureColumn("progress", column.name, column.definition); err != nil {
			return err
		}
	}
	// Existing installations already treated any persisted position (or a
	// completed row) as started. Preserve that meaning while new playback rows
	// can remain private preference-only rows until the 30 second threshold.
	if _, err := s.db.Exec("UPDATE progress SET started=1,started_at=COALESCE(started_at,updated_at) WHERE started=0 AND (position_seconds>0 OR watched=1)"); err != nil {
		return err
	}
	for _, migration := range []struct {
		key string
		run func(*sql.Tx) error
	}{
		{"catalog_relations_v1", indexCatalogRelations},
		{"catalog_media_titles_v1", indexCatalogTitles},
		{"catalog_media_titles_fts_v1", indexCatalogTitleText},
		{"movie_companies_v1", indexMovieCompanies},
	} {
		if err := s.migrateOnce(migration.key, migration.run); err != nil {
			return fmt.Errorf("migration %s: %w", migration.key, err)
		}
	}
	return nil
}

func (s *Store) migrateSharedMetadata() error {
	hasUserID, err := s.tableHasColumn("metadata", "user_id")
	if err != nil || !hasUserID {
		return err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.Exec("DROP TABLE IF EXISTS metadata_shared_migration"); err != nil {
		return err
	}
	if _, err = tx.Exec(`CREATE TABLE metadata_shared_migration (
		media_type TEXT NOT NULL,
		tmdb_id INTEGER NOT NULL,
		language TEXT NOT NULL,
		payload BLOB NOT NULL,
		updated_at TEXT NOT NULL,
		PRIMARY KEY(media_type,tmdb_id,language)
	)`); err != nil {
		return err
	}
	rows, err := tx.Query(`SELECT user_id,media_type,tmdb_id,language,payload,updated_at
		FROM metadata ORDER BY updated_at,user_id`)
	if err != nil {
		return err
	}
	type legacyDocument struct {
		mediaType, language, updatedAt string
		tmdbID                         int
		payload                        []byte
	}
	documents := []legacyDocument{}
	for rows.Next() {
		var userID int64
		var document legacyDocument
		if err := rows.Scan(&userID, &document.mediaType, &document.tmdbID, &document.language, &document.payload, &document.updatedAt); err != nil {
			rows.Close()
			return err
		}
		documents = append(documents, document)
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for _, document := range documents {
		if _, err = tx.Exec(`INSERT INTO metadata_shared_migration(media_type,tmdb_id,language,payload,updated_at)
			VALUES(?,?,?,?,?) ON CONFLICT(media_type,tmdb_id,language) DO UPDATE SET
			payload=excluded.payload,updated_at=excluded.updated_at`, document.mediaType, document.tmdbID,
			NormalizeLanguage(document.language), document.payload, document.updatedAt); err != nil {
			return err
		}
	}
	if _, err = tx.Exec("DROP TABLE metadata"); err != nil {
		return err
	}
	if _, err = tx.Exec("ALTER TABLE metadata_shared_migration RENAME TO metadata"); err != nil {
		return err
	}
	return tx.Commit()
}

// migrateOnce runs a migration unless this database has already been through it.
func (s *Store) migrateOnce(key string, migrate func(*sql.Tx) error) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var state string
	if err := tx.QueryRow("SELECT value FROM app_state WHERE key=?", key).Scan(&state); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if state == "complete" {
		return nil
	}
	if err := migrate(tx); err != nil {
		return err
	}
	if _, err := tx.Exec(`INSERT INTO app_state(key,value) VALUES(?,'complete') ON CONFLICT(key) DO UPDATE SET value=excluded.value`, key); err != nil {
		return err
	}
	return tx.Commit()
}

func indexCatalogRelations(tx *sql.Tx) error {
	stamp := now()
	statements := []struct {
		query string
		args  []any
	}{
		{`INSERT OR IGNORE INTO genres(media_type,tmdb_id)
		 SELECT media_type,CAST(value AS INTEGER) FROM catalog_media,json_each(catalog_media.features,'$.genres') WHERE CAST(value AS INTEGER)>0`, nil},
		{`INSERT OR IGNORE INTO media_genres(media_type,media_tmdb_id,genre_tmdb_id,updated_at)
		 SELECT media_type,tmdb_id,CAST(value AS INTEGER),? FROM catalog_media,json_each(catalog_media.features,'$.genres') WHERE CAST(value AS INTEGER)>0`, []any{stamp}},
		{`INSERT OR IGNORE INTO keywords(tmdb_id,name,normalized_name,updated_at)
		 SELECT DISTINCT CAST(value AS INTEGER),'','',? FROM catalog_media,json_each(catalog_media.features,'$.keywords') WHERE CAST(value AS INTEGER)>0`, []any{stamp}},
		{`INSERT OR IGNORE INTO media_keywords(media_type,media_tmdb_id,keyword_tmdb_id,updated_at)
		 SELECT media_type,tmdb_id,CAST(value AS INTEGER),? FROM catalog_media,json_each(catalog_media.features,'$.keywords') WHERE CAST(value AS INTEGER)>0`, []any{stamp}},
	}
	for _, statement := range statements {
		if _, err := tx.Exec(statement.query, statement.args...); err != nil {
			return err
		}
	}
	return nil
}

func indexCatalogTitles(tx *sql.Tx) error {
	type sourceDocument struct {
		mediaType, source, language, title, originalTitle string
		tmdbID                                            int
		payload                                           []byte
	}
	documents := []sourceDocument{}
	rows, err := tx.Query(`SELECT media_type,tmdb_id,'catalog','',payload,title,original_title FROM catalog_media
		UNION ALL SELECT media_type,tmdb_id,'metadata',language,payload,'','' FROM metadata WHERE media_type IN ('movie','tv')`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var document sourceDocument
		if err := rows.Scan(&document.mediaType, &document.tmdbID, &document.source, &document.language, &document.payload, &document.title, &document.originalTitle); err != nil {
			rows.Close()
			return err
		}
		documents = append(documents, document)
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for _, document := range documents {
		aliases := mediaTitleAliases(document.mediaType, document.language, document.payload, document.title, document.originalTitle)
		if err := replaceCatalogTitleAliases(context.Background(), tx, document.mediaType, document.tmdbID, document.source, NormalizeLanguage(document.language), aliases); err != nil {
			return err
		}
	}
	return nil
}

func indexCatalogTitleText(tx *sql.Tx) error {
	if _, err := tx.Exec(`DELETE FROM catalog_media_titles_fts`); err != nil {
		return err
	}
	if _, err := tx.Exec(`INSERT INTO catalog_media_titles_fts(normalized_title,media_type,media_tmdb_id,source,language,title)
		SELECT normalized_title,media_type,media_tmdb_id,source,language,title FROM catalog_media_titles`); err != nil {
		return err
	}
	return nil
}

// indexMovieCompanies covers the movies that were stored before their
// companies were.
func indexMovieCompanies(tx *sql.Tx) error {
	rows, err := tx.Query(`SELECT tmdb_id,payload FROM metadata WHERE media_type='movie'
		AND NOT EXISTS(SELECT 1 FROM media_companies WHERE media_type='movie' AND media_tmdb_id=metadata.tmdb_id)`)
	if err != nil {
		return err
	}
	defer rows.Close()
	companies := map[int][]Company{}
	for rows.Next() {
		var id int
		var payload []byte
		if err := rows.Scan(&id, &payload); err != nil {
			return err
		}
		var movie struct {
			Companies []struct {
				ID            int    `json:"id"`
				Name          string `json:"name"`
				LogoPath      string `json:"logo_path"`
				OriginCountry string `json:"origin_country"`
			} `json:"production_companies"`
		}
		if json.Unmarshal(payload, &movie) != nil {
			continue
		}
		for _, company := range movie.Companies {
			companies[id] = append(companies[id], Company{TMDBID: company.ID, Name: company.Name, LogoPath: company.LogoPath, OriginCountry: company.OriginCountry})
		}
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for id, produced := range companies {
		if err := replaceCompanies(context.Background(), tx, CatalogKey{MediaType: "movie", TMDBID: id}, produced); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) tableHasColumn(table, name string) (bool, error) {
	rows, err := s.db.Query("PRAGMA table_info(" + table + ")")
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var cid, notNull, primaryKey int
		var columnName, columnType string
		var defaultValue any
		if err := rows.Scan(&cid, &columnName, &columnType, &notNull, &defaultValue, &primaryKey); err != nil {
			return false, err
		}
		if columnName == name {
			return true, nil
		}
	}
	return false, rows.Err()
}

func (s *Store) ensureColumn(table, name, definition string) error {
	found, err := s.tableHasColumn(table, name)
	if err != nil || found {
		return err
	}
	_, err = s.db.Exec("ALTER TABLE " + table + " ADD COLUMN " + name + " " + definition)
	return err
}
