package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"unicode/utf8"
)

// lastRune follows every other character, so [prefix, prefix+lastRune) is
// everything that begins with prefix.
const lastRune = "\U0010ffff"

type LocalCatalogDocument struct {
	CatalogKey
	Payload []byte
}

type catalogTitleAlias struct {
	Language string
	Title    string
}

type mediaTitleDocument struct {
	Title         string `json:"title"`
	Name          string `json:"name"`
	OriginalTitle string `json:"original_title"`
	OriginalName  string `json:"original_name"`
	Translations  struct {
		Results []struct {
			Language string `json:"iso_639_1"`
			Country  string `json:"iso_3166_1"`
			Data     struct {
				Title string `json:"title"`
				Name  string `json:"name"`
			} `json:"data"`
		} `json:"translations"`
	} `json:"translations"`
}

func mediaTitleAliases(mediaType, language string, payload []byte, title, originalTitle string) []catalogTitleAlias {
	var document mediaTitleDocument
	_ = json.Unmarshal(payload, &document)
	if mediaType == "tv" {
		if title == "" {
			title = document.Name
		}
		if originalTitle == "" {
			originalTitle = document.OriginalName
		}
	} else {
		if title == "" {
			title = document.Title
		}
		if originalTitle == "" {
			originalTitle = document.OriginalTitle
		}
	}
	aliases := []catalogTitleAlias{{Language: language, Title: title}, {Title: originalTitle}}
	for _, translation := range document.Translations.Results {
		translatedTitle := translation.Data.Title
		if mediaType == "tv" {
			translatedTitle = translation.Data.Name
		}
		translationLanguage := strings.TrimSpace(translation.Language)
		if country := strings.TrimSpace(translation.Country); translationLanguage != "" && country != "" {
			translationLanguage += "-" + country
		}
		aliases = append(aliases, catalogTitleAlias{Language: translationLanguage, Title: translatedTitle})
	}
	return aliases
}

// replaceCatalogTitleAliases indexes the titles under which a document can be
// found. Deleting from the text index reads all of it, so nothing is touched
// when the titles are the same as before, which is almost always.
func replaceCatalogTitleAliases(ctx context.Context, tx *sql.Tx, mediaType string, tmdbID int, source, language string, aliases []catalogTitleAlias) error {
	language = NormalizeLanguage(language)
	scope, args := "media_type=? AND media_tmdb_id=? AND source=?", []any{mediaType, tmdbID, source}
	if source == "metadata" {
		scope, args = scope+" AND language=?", append(args, language)
	}
	wanted := []catalogTitleAlias{}
	seen := map[catalogTitleAlias]bool{}
	for _, alias := range aliases {
		aliasLanguage := NormalizeLanguage(alias.Language)
		if source == "metadata" && strings.TrimSpace(alias.Language) == "" {
			aliasLanguage = language
		}
		key := catalogTitleAlias{Language: aliasLanguage, Title: NormalizeName(alias.Title)}
		if key.Title == "" || seen[key] {
			continue
		}
		seen[key] = true
		wanted = append(wanted, catalogTitleAlias{Language: aliasLanguage, Title: strings.TrimSpace(alias.Title)})
	}
	indexed, err := catalogTitleAliases(ctx, tx, scope, args)
	if err != nil {
		return err
	}
	if len(indexed) == len(wanted) && !slices.ContainsFunc(wanted, func(alias catalogTitleAlias) bool { return !indexed[alias] }) {
		return nil
	}
	if len(indexed) > 0 {
		for _, table := range []string{"catalog_media_titles", "catalog_media_titles_fts"} {
			if _, err := tx.ExecContext(ctx, "DELETE FROM "+table+" WHERE "+scope, args...); err != nil {
				return err
			}
		}
	}
	for _, alias := range wanted {
		result, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO catalog_media_titles(media_type,media_tmdb_id,source,language,title,normalized_title) VALUES(?,?,?,?,?,?)`, mediaType, tmdbID, source, alias.Language, alias.Title, NormalizeName(alias.Title))
		if err != nil {
			return err
		}
		if inserted, _ := result.RowsAffected(); inserted == 0 {
			continue
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO catalog_media_titles_fts(normalized_title,media_type,media_tmdb_id,source,language,title) VALUES(?,?,?,?,?,?)`, NormalizeName(alias.Title), mediaType, tmdbID, source, alias.Language, alias.Title); err != nil {
			return err
		}
	}
	return nil
}

func catalogTitleAliases(ctx context.Context, tx *sql.Tx, scope string, args []any) (map[catalogTitleAlias]bool, error) {
	rows, err := tx.QueryContext(ctx, "SELECT language,title FROM catalog_media_titles WHERE "+scope, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	aliases := map[catalogTitleAlias]bool{}
	for rows.Next() {
		var alias catalogTitleAlias
		if err := rows.Scan(&alias.Language, &alias.Title); err != nil {
			return nil, err
		}
		aliases[alias] = true
	}
	return aliases, rows.Err()
}

func catalogFTSQuery(normalized string) string {
	return `"` + strings.ReplaceAll(normalized, `"`, `""`) + `"`
}

func (s *Store) SearchLocalCatalog(ctx context.Context, mediaType, query, language string, limit int) ([]LocalCatalogDocument, int, error) {
	normalized := NormalizeName(query)
	if normalized == "" || (mediaType != "movie" && mediaType != "tv") {
		return []LocalCatalogDocument{}, 0, nil
	}
	if limit <= 0 || limit > 100 {
		limit = 40
	}
	queryIDs := func(searchTable, searchPredicate string, searchArgs []any, queryLimit int) ([]int, error) {
		args := []any{normalized, normalized, normalized, NormalizeLanguage(language), NormalizeLanguage(language), mediaType}
		args = append(args, searchArgs...)
		args = append(args, queryLimit)
		rows, err := s.db.QueryContext(ctx, `SELECT media_tmdb_id,
		MIN(CASE WHEN normalized_title=? THEN 0 WHEN substr(normalized_title,1,length(?))=? THEN 1 ELSE 2 END) AS match_rank,
		MAX(CASE WHEN language=? OR substr(language,1,2)=substr(?,1,2) THEN 1 ELSE 0 END) AS locale_rank,
		COALESCE(MAX(catalog_media.popularity),0) AS popularity
		FROM `+searchTable+` LEFT JOIN catalog_media ON catalog_media.media_type=`+searchTable+`.media_type AND catalog_media.tmdb_id=`+searchTable+`.media_tmdb_id
		WHERE `+searchTable+`.media_type=? AND `+searchPredicate+`
		GROUP BY media_tmdb_id ORDER BY match_rank,locale_rank DESC,popularity DESC,media_tmdb_id LIMIT ?`, args...)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		ids := []int{}
		for rows.Next() {
			var id, matchRank, localeRank int
			var popularity float64
			if err = rows.Scan(&id, &matchRank, &localeRank, &popularity); err != nil {
				return nil, err
			}
			ids = append(ids, id)
		}
		return ids, rows.Err()
	}
	// Prefix matches can use the ordinary B-tree and are both the most relevant
	// and the cheapest live result. Only consult the trigram index when they do
	// not fill the response.
	ids, err := queryIDs("catalog_media_titles", "normalized_title>=? AND normalized_title<?", []any{normalized, normalized + lastRune}, limit)
	if err != nil {
		return nil, 0, err
	}
	if len(ids) < limit && utf8.RuneCountInString(normalized) >= 3 {
		containsIDs, containsErr := queryIDs("catalog_media_titles_fts", "catalog_media_titles_fts MATCH ?", []any{catalogFTSQuery(normalized)}, limit*2)
		if containsErr != nil {
			return nil, 0, containsErr
		}
		seen := make(map[int]bool, len(ids))
		for _, id := range ids {
			seen[id] = true
		}
		for _, id := range containsIDs {
			if !seen[id] {
				ids = append(ids, id)
				seen[id] = true
				if len(ids) == limit {
					break
				}
			}
		}
	}
	documents := make([]LocalCatalogDocument, 0, len(ids))
	for _, id := range ids {
		var payload []byte
		err = s.db.QueryRowContext(ctx, `SELECT payload FROM metadata WHERE media_type=? AND tmdb_id=? AND language=?`, mediaType, id, NormalizeLanguage(language)).Scan(&payload)
		if errors.Is(err, sql.ErrNoRows) {
			err = s.db.QueryRowContext(ctx, `SELECT payload FROM catalog_media WHERE media_type=? AND tmdb_id=?`, mediaType, id).Scan(&payload)
		}
		if errors.Is(err, sql.ErrNoRows) {
			err = s.db.QueryRowContext(ctx, `SELECT payload FROM metadata WHERE media_type=? AND tmdb_id=? ORDER BY CASE WHEN language='en-US' THEN 0 ELSE 1 END,updated_at DESC LIMIT 1`, mediaType, id).Scan(&payload)
		}
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				continue
			}
			return nil, 0, err
		}
		documents = append(documents, LocalCatalogDocument{CatalogKey: CatalogKey{MediaType: mediaType, TMDBID: id}, Payload: payload})
	}
	return documents, len(documents), nil
}
