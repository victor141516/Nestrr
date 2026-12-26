package store

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"time"
)

type Keyword struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

func scanKeywords(rows *sql.Rows) ([]Keyword, error) {
	values := []Keyword{}
	for rows.Next() {
		var value Keyword
		if err := rows.Scan(&value.ID, &value.Name); err != nil {
			return nil, err
		}
		values = append(values, value)
	}
	return values, rows.Err()
}

const keywordCatalogStamp = "keyword_catalog_updated_at"

// PutKeywordCatalog imports the complete list of keywords. It takes turns with
// other writers, because the list is long, and only counts once it is whole.
func (s *Store) PutKeywordCatalog(ctx context.Context, keywords []Keyword, updatedAt time.Time) error {
	stamp := timestamp(updatedAt)
	for chunk := range slices.Chunk(keywords, 2000) {
		if err := s.putKeywords(ctx, chunk, stamp); err != nil {
			return err
		}
	}
	_, err := s.exec(ctx, `INSERT INTO app_state(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, keywordCatalogStamp, stamp)
	return err
}

func (s *Store) putKeywords(ctx context.Context, keywords []Keyword, stamp string) error {
	tx, err := s.beginWrite(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	statement, err := tx.PrepareContext(ctx, `INSERT INTO keywords(tmdb_id,name,normalized_name,updated_at) VALUES(?,?,?,?)
		ON CONFLICT(tmdb_id) DO UPDATE SET name=excluded.name,normalized_name=excluded.normalized_name,updated_at=excluded.updated_at
		WHERE keywords.name<>excluded.name`)
	if err != nil {
		return err
	}
	defer statement.Close()
	for _, keyword := range keywords {
		name := strings.TrimSpace(keyword.Name)
		if keyword.ID <= 0 || name == "" {
			continue
		}
		if _, err = statement.ExecContext(ctx, keyword.ID, name, NormalizeName(name), stamp); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// KeywordCatalogUpdatedAt returns when the list was last imported, or the zero
// time if it never was.
func (s *Store) KeywordCatalogUpdatedAt(ctx context.Context) (time.Time, error) {
	var raw string
	err := s.DB.QueryRowContext(ctx, "SELECT value FROM app_state WHERE key=?", keywordCatalogStamp).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return time.Time{}, nil
	}
	if err != nil {
		return time.Time{}, err
	}
	return time.Parse(time.RFC3339Nano, raw)
}

// KeywordsWithPrefix returns the keywords that begin with the query.
func (s *Store) KeywordsWithPrefix(ctx context.Context, query string, limit int) ([]Keyword, error) {
	normalized := NormalizeName(query)
	return s.searchKeywords(ctx, normalized, limit, "normalized_name>=? AND normalized_name<?", normalized, normalized+lastRune)
}

// KeywordsContaining returns the keywords that have the query after their
// beginning.
func (s *Store) KeywordsContaining(ctx context.Context, query string, limit int) ([]Keyword, error) {
	normalized := NormalizeName(query)
	return s.searchKeywords(ctx, normalized, limit, "instr(normalized_name,?)>1", normalized)
}

func (s *Store) searchKeywords(ctx context.Context, normalized string, limit int, where string, args ...any) ([]Keyword, error) {
	if normalized == "" || limit <= 0 {
		return []Keyword{}, nil
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT tmdb_id,name FROM keywords WHERE name<>'' AND `+where+` ORDER BY normalized_name,tmdb_id LIMIT ?`, append(args, limit)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanKeywords(rows)
}

func (s *Store) KeywordsByIDs(ctx context.Context, ids []int) ([]Keyword, error) {
	ids = uniquePositiveIDs(ids)
	if len(ids) == 0 {
		return []Keyword{}, nil
	}
	rows, err := s.DB.QueryContext(ctx, "SELECT tmdb_id,name FROM keywords WHERE tmdb_id IN ("+placeholders(len(ids))+")", anySlice(ids)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found, err := scanKeywords(rows)
	if err != nil {
		return nil, err
	}
	return inRequestedOrder(ids, found, func(value Keyword) int { return value.ID }), nil
}
