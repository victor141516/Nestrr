package store

import (
	"context"
	"database/sql"
	"strings"
	"time"
)

type Person struct {
	TMDBID             int     `json:"id"`
	Name               string  `json:"name"`
	ProfilePath        string  `json:"profilePath,omitempty"`
	KnownForDepartment string  `json:"knownForDepartment,omitempty"`
	Popularity         float64 `json:"popularity,omitempty"`
	Adult              bool    `json:"adult,omitempty"`
}

func upsertPerson(ctx context.Context, tx *sql.Tx, person Person, updatedAt string) error {
	if person.TMDBID <= 0 || strings.TrimSpace(person.Name) == "" {
		return nil
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO people(tmdb_id,name,normalized_name,profile_path,known_for_department,popularity,adult,updated_at)
		VALUES(?,?,?,?,?,?,?,?)
		ON CONFLICT(tmdb_id) DO UPDATE SET
		 name=excluded.name,
		 normalized_name=excluded.normalized_name,
		 profile_path=CASE WHEN excluded.profile_path<>'' THEN excluded.profile_path ELSE people.profile_path END,
		 known_for_department=CASE WHEN excluded.known_for_department<>'' THEN excluded.known_for_department ELSE people.known_for_department END,
		 popularity=MAX(people.popularity,excluded.popularity),
		 adult=excluded.adult,
		 updated_at=excluded.updated_at`,
		person.TMDBID, strings.TrimSpace(person.Name), NormalizeName(person.Name), strings.TrimSpace(person.ProfilePath), strings.TrimSpace(person.KnownForDepartment), person.Popularity, person.Adult, updatedAt)
	return err
}

func scanPeople(rows *sql.Rows) ([]Person, error) {
	people := []Person{}
	for rows.Next() {
		var person Person
		if err := rows.Scan(&person.TMDBID, &person.Name, &person.ProfilePath, &person.KnownForDepartment, &person.Popularity, &person.Adult); err != nil {
			return nil, err
		}
		people = append(people, person)
	}
	return people, rows.Err()
}

func (s *Store) SearchPeople(ctx context.Context, query string, limit int) ([]Person, error) {
	normalized := NormalizeName(query)
	if normalized == "" {
		return []Person{}, nil
	}
	if limit <= 0 || limit > 30 {
		limit = 12
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT tmdb_id,name,profile_path,known_for_department,popularity,adult
		FROM people
		WHERE adult=0 AND instr(normalized_name,?)>0
		ORDER BY CASE WHEN normalized_name=? THEN 0 WHEN substr(normalized_name,1,length(?))=? THEN 1 ELSE 2 END,
		 popularity DESC,name COLLATE NOCASE
		LIMIT ?`, normalized, normalized, normalized, normalized, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanPeople(rows)
}

func (s *Store) PeopleByIDs(ctx context.Context, ids []int) ([]Person, error) {
	ids = uniquePositiveIDs(ids)
	if len(ids) == 0 {
		return []Person{}, nil
	}
	rows, err := s.DB.QueryContext(ctx, "SELECT tmdb_id,name,profile_path,known_for_department,popularity,adult FROM people WHERE tmdb_id IN ("+placeholders(len(ids))+")", anySlice(ids)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found, err := scanPeople(rows)
	if err != nil {
		return nil, err
	}
	return inRequestedOrder(ids, found, func(value Person) int { return value.TMDBID }), nil
}

func (s *Store) PutPersonSearch(ctx context.Context, query, language string, people []Person) error {
	normalized := NormalizeName(query)
	if normalized == "" {
		return nil
	}
	tx, err := s.beginWrite(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	stamp := now()
	if _, err := tx.ExecContext(ctx, `INSERT INTO person_searches(normalized_query,language,fetched_at) VALUES(?,?,?)
		ON CONFLICT(normalized_query,language) DO UPDATE SET fetched_at=excluded.fetched_at`, normalized, language, stamp); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM person_search_results WHERE normalized_query=? AND language=?", normalized, language); err != nil {
		return err
	}
	seen := map[int]bool{}
	for order, person := range people {
		if person.TMDBID <= 0 || seen[person.TMDBID] {
			continue
		}
		seen[person.TMDBID] = true
		if err := upsertPerson(ctx, tx.Tx, person, stamp); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO person_search_results(normalized_query,language,person_tmdb_id,result_order) VALUES(?,?,?,?)`, normalized, language, person.TMDBID, order); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) CachedPersonSearch(ctx context.Context, query, language string, maxAge time.Duration) ([]Person, bool, error) {
	normalized := NormalizeName(query)
	var fetched string
	if err := s.DB.QueryRowContext(ctx, "SELECT fetched_at FROM person_searches WHERE normalized_query=? AND language=?", normalized, language).Scan(&fetched); err != nil {
		if err == sql.ErrNoRows {
			return nil, false, nil
		}
		return nil, false, err
	}
	fetchedAt, err := time.Parse(time.RFC3339Nano, fetched)
	if err != nil || time.Since(fetchedAt) > maxAge {
		return nil, false, nil
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT p.tmdb_id,p.name,p.profile_path,p.known_for_department,p.popularity,p.adult
		FROM person_search_results r JOIN people p ON p.tmdb_id=r.person_tmdb_id
		WHERE r.normalized_query=? AND r.language=? ORDER BY r.result_order`, normalized, language)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	people, err := scanPeople(rows)
	return people, true, err
}
