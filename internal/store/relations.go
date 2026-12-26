package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

type Genre struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

type MediaCredit struct {
	CreditKey    string
	PersonTMDBID int
	CreditKind   string
	Department   string
	Job          string
	Character    string
	Order        int
}

// PutGenreCatalog stores the names of the genres in one language.
func (s *Store) PutGenreCatalog(ctx context.Context, mediaType, language string, genres []Genre) error {
	if mediaType != "movie" && mediaType != "tv" {
		return fmt.Errorf("invalid genre media type")
	}
	tx, err := s.beginWrite(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, genre := range genres {
		if genre.ID <= 0 || strings.TrimSpace(genre.Name) == "" {
			continue
		}
		if err = putGenre(ctx, tx.Tx, mediaType, NormalizeLanguage(language), genre); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func putGenre(ctx context.Context, tx *sql.Tx, mediaType, language string, genre Genre) error {
	if _, err := tx.ExecContext(ctx, "INSERT OR IGNORE INTO genres(media_type,tmdb_id) VALUES(?,?)", mediaType, genre.ID); err != nil {
		return err
	}
	name := strings.TrimSpace(genre.Name)
	if name == "" {
		return nil
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO genre_names(media_type,genre_tmdb_id,language,name,normalized_name,updated_at)
		VALUES(?,?,?,?,?,?) ON CONFLICT(media_type,genre_tmdb_id,language) DO UPDATE SET
		name=excluded.name,normalized_name=excluded.normalized_name,updated_at=excluded.updated_at`, mediaType, genre.ID, language, name, NormalizeName(name), now())
	return err
}

func replaceGenres(ctx context.Context, tx *sql.Tx, media CatalogKey, language string, genres []Genre) error {
	if _, err := tx.ExecContext(ctx, "DELETE FROM media_genres WHERE media_type=? AND media_tmdb_id=?", media.MediaType, media.TMDBID); err != nil {
		return err
	}
	for _, genre := range genres {
		if genre.ID <= 0 {
			continue
		}
		if err := putGenre(ctx, tx, media.MediaType, language, genre); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO media_genres(media_type,media_tmdb_id,genre_tmdb_id,updated_at) VALUES(?,?,?,?)`, media.MediaType, media.TMDBID, genre.ID, now()); err != nil {
			return err
		}
	}
	return nil
}

func replaceKeywords(ctx context.Context, tx *sql.Tx, media CatalogKey, keywords []Keyword) error {
	if _, err := tx.ExecContext(ctx, "DELETE FROM media_keywords WHERE media_type=? AND media_tmdb_id=?", media.MediaType, media.TMDBID); err != nil {
		return err
	}
	for _, keyword := range keywords {
		if keyword.ID <= 0 {
			continue
		}
		name := strings.TrimSpace(keyword.Name)
		if _, err := tx.ExecContext(ctx, `INSERT INTO keywords(tmdb_id,name,normalized_name,updated_at) VALUES(?,?,?,?)
			ON CONFLICT(tmdb_id) DO UPDATE SET name=excluded.name,normalized_name=excluded.normalized_name,updated_at=excluded.updated_at
			WHERE excluded.name<>''`, keyword.ID, name, NormalizeName(name), now()); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO media_keywords(media_type,media_tmdb_id,keyword_tmdb_id,updated_at) VALUES(?,?,?,?)`, media.MediaType, media.TMDBID, keyword.ID, now()); err != nil {
			return err
		}
	}
	return nil
}

// ReplaceMediaCompanies stores the companies that produced a title.
func (s *Store) ReplaceMediaCompanies(ctx context.Context, media CatalogKey, companies []Company) error {
	tx, err := s.beginWrite(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = replaceCompanies(ctx, tx.Tx, media, companies); err != nil {
		return err
	}
	return tx.Commit()
}

func replaceCompanies(ctx context.Context, tx *sql.Tx, media CatalogKey, companies []Company) error {
	if _, err := tx.ExecContext(ctx, "DELETE FROM media_companies WHERE media_type=? AND media_tmdb_id=?", media.MediaType, media.TMDBID); err != nil {
		return err
	}
	for _, company := range companies {
		if company.TMDBID <= 0 || strings.TrimSpace(company.Name) == "" {
			continue
		}
		if err := upsertCompany(ctx, tx, company, now()); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO media_companies(media_type,media_tmdb_id,company_tmdb_id,updated_at) VALUES(?,?,?,?)`, media.MediaType, media.TMDBID, company.TMDBID, now()); err != nil {
			return err
		}
	}
	return nil
}

// creatorCredit identifies the credits of the creators of a show. They are
// part of its complete document, not of its credits.
const creatorCredit = "creator:"

func CreatorCreditKey(personID int) string { return creatorCredit + strconv.Itoa(personID) }

// ReplaceMediaCredits stores the cast and crew of a title.
func (s *Store) ReplaceMediaCredits(ctx context.Context, media CatalogKey, people []Person, credits []MediaCredit) error {
	tx, err := s.beginWrite(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "DELETE FROM media_credits WHERE media_type=? AND media_tmdb_id=? AND credit_key NOT LIKE ?", media.MediaType, media.TMDBID, creatorCredit+"%"); err != nil {
		return err
	}
	if err = insertCredits(ctx, tx.Tx, media, people, credits); err != nil {
		return err
	}
	return tx.Commit()
}

func insertCredits(ctx context.Context, tx *sql.Tx, media CatalogKey, people []Person, credits []MediaCredit) error {
	known := make(map[int]bool, len(people))
	for _, person := range people {
		if person.TMDBID <= 0 || strings.TrimSpace(person.Name) == "" {
			continue
		}
		if err := upsertPerson(ctx, tx, person, now()); err != nil {
			return err
		}
		known[person.TMDBID] = true
	}
	for _, credit := range credits {
		if !known[credit.PersonTMDBID] || credit.CreditKey == "" {
			continue
		}
		if _, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO media_credits(media_type,media_tmdb_id,credit_key,person_tmdb_id,credit_kind,department,job,character_name,billing_order,updated_at)
			VALUES(?,?,?,?,?,?,?,?,?,?)`, media.MediaType, media.TMDBID, credit.CreditKey, credit.PersonTMDBID, credit.CreditKind, credit.Department, credit.Job, credit.Character, credit.Order, now()); err != nil {
			return err
		}
	}
	return nil
}

// LocalMediaForPeople returns the stored documents of the titles in which
// every one of the given people acts and directs, respectively.
func (s *Store) LocalMediaForPeople(ctx context.Context, language, mediaType string, castIDs, directorIDs []int) ([]json.RawMessage, error) {
	credited := `SELECT media_tmdb_id FROM media_credits WHERE media_type=? AND credit_kind=? AND (?='' OR job=?) AND person_tmdb_id IN (%s) GROUP BY media_tmdb_id HAVING COUNT(DISTINCT person_tmdb_id)=?`
	conditions, args := []string{}, []any{}
	for _, role := range []struct {
		kind, job string
		ids       []int
	}{{"cast", "", castIDs}, {"crew", "Director", directorIDs}} {
		if ids := uniquePositiveIDs(role.ids); len(ids) > 0 {
			conditions = append(conditions, fmt.Sprintf(credited, placeholders(len(ids))))
			args = append(args, mediaType, role.kind, role.job, role.job)
			args = append(append(args, anySlice(ids)...), len(ids))
		}
	}
	return s.localMedia(ctx, language, mediaType, conditions, args)
}

// LocalMediaForCompanies returns the stored documents of the titles that all
// of the given companies produced.
func (s *Store) LocalMediaForCompanies(ctx context.Context, language, mediaType string, companyIDs []int) ([]json.RawMessage, error) {
	ids := uniquePositiveIDs(companyIDs)
	if len(ids) == 0 {
		return []json.RawMessage{}, nil
	}
	condition := `SELECT media_tmdb_id FROM media_companies WHERE media_type=? AND company_tmdb_id IN (` + placeholders(len(ids)) + `) GROUP BY media_tmdb_id HAVING COUNT(DISTINCT company_tmdb_id)=?`
	return s.localMedia(ctx, language, mediaType, []string{condition}, append(append([]any{mediaType}, anySlice(ids)...), len(ids)))
}

func (s *Store) localMedia(ctx context.Context, language, mediaType string, conditions []string, args []any) ([]json.RawMessage, error) {
	results := []json.RawMessage{}
	if len(conditions) == 0 {
		return results, nil
	}
	where := "tmdb_id IN (" + strings.Join(conditions, ") AND tmdb_id IN (") + ") AND media_type=? AND language=?"
	documents, err := s.metadataDocuments(ctx, where, append(args, mediaType, NormalizeLanguage(language))...)
	for _, document := range documents {
		results = append(results, document.Payload)
	}
	return results, err
}
