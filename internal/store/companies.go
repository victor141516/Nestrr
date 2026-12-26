package store

import (
	"context"
	"database/sql"
	"strings"
	"time"
)

type Company struct {
	TMDBID        int    `json:"id"`
	Name          string `json:"name"`
	LogoPath      string `json:"logoPath,omitempty"`
	OriginCountry string `json:"originCountry,omitempty"`
}

func upsertCompany(ctx context.Context, tx *sql.Tx, company Company, updatedAt string) error {
	if company.TMDBID <= 0 || strings.TrimSpace(company.Name) == "" {
		return nil
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO companies(tmdb_id,name,normalized_name,logo_path,origin_country,updated_at)
		VALUES(?,?,?,?,?,?)
		ON CONFLICT(tmdb_id) DO UPDATE SET
		 name=excluded.name,
		 normalized_name=excluded.normalized_name,
		 logo_path=CASE WHEN excluded.logo_path<>'' THEN excluded.logo_path ELSE companies.logo_path END,
		 origin_country=CASE WHEN excluded.origin_country<>'' THEN excluded.origin_country ELSE companies.origin_country END,
		 updated_at=excluded.updated_at`, company.TMDBID, strings.TrimSpace(company.Name), NormalizeName(company.Name), strings.TrimSpace(company.LogoPath), strings.TrimSpace(company.OriginCountry), updatedAt)
	return err
}

func scanCompanies(rows *sql.Rows) ([]Company, error) {
	companies := []Company{}
	for rows.Next() {
		var company Company
		if err := rows.Scan(&company.TMDBID, &company.Name, &company.LogoPath, &company.OriginCountry); err != nil {
			return nil, err
		}
		companies = append(companies, company)
	}
	return companies, rows.Err()
}

func (s *Store) SearchCompanies(ctx context.Context, query string, limit int) ([]Company, error) {
	normalized := NormalizeName(query)
	if normalized == "" {
		return []Company{}, nil
	}
	if limit <= 0 || limit > 30 {
		limit = 12
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT tmdb_id,name,logo_path,origin_country FROM companies
		WHERE instr(normalized_name,?)>0
		ORDER BY CASE WHEN normalized_name=? THEN 0 WHEN substr(normalized_name,1,length(?))=? THEN 1 ELSE 2 END,name COLLATE NOCASE LIMIT ?`, normalized, normalized, normalized, normalized, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanCompanies(rows)
}

func (s *Store) CompaniesByIDs(ctx context.Context, ids []int) ([]Company, error) {
	ids = uniquePositiveIDs(ids)
	if len(ids) == 0 {
		return []Company{}, nil
	}
	rows, err := s.DB.QueryContext(ctx, "SELECT tmdb_id,name,logo_path,origin_country FROM companies WHERE tmdb_id IN ("+placeholders(len(ids))+")", anySlice(ids)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found, err := scanCompanies(rows)
	if err != nil {
		return nil, err
	}
	return inRequestedOrder(ids, found, func(value Company) int { return value.TMDBID }), nil
}

func (s *Store) PutCompanySearch(ctx context.Context, query, language string, companies []Company) error {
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
	if _, err := tx.ExecContext(ctx, `INSERT INTO company_searches(normalized_query,language,fetched_at) VALUES(?,?,?) ON CONFLICT(normalized_query,language) DO UPDATE SET fetched_at=excluded.fetched_at`, normalized, language, stamp); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM company_search_results WHERE normalized_query=? AND language=?", normalized, language); err != nil {
		return err
	}
	seen := map[int]bool{}
	for order, company := range companies {
		if company.TMDBID <= 0 || seen[company.TMDBID] {
			continue
		}
		seen[company.TMDBID] = true
		if err := upsertCompany(ctx, tx.Tx, company, stamp); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO company_search_results(normalized_query,language,company_tmdb_id,result_order) VALUES(?,?,?,?)`, normalized, language, company.TMDBID, order); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) CachedCompanySearch(ctx context.Context, query, language string, maxAge time.Duration) ([]Company, bool, error) {
	normalized := NormalizeName(query)
	var fetched string
	if err := s.DB.QueryRowContext(ctx, "SELECT fetched_at FROM company_searches WHERE normalized_query=? AND language=?", normalized, language).Scan(&fetched); err != nil {
		if err == sql.ErrNoRows {
			return nil, false, nil
		}
		return nil, false, err
	}
	fetchedAt, err := time.Parse(time.RFC3339Nano, fetched)
	if err != nil || time.Since(fetchedAt) > maxAge {
		return nil, false, nil
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT c.tmdb_id,c.name,c.logo_path,c.origin_country FROM company_search_results r JOIN companies c ON c.tmdb_id=r.company_tmdb_id WHERE r.normalized_query=? AND r.language=? ORDER BY r.result_order`, normalized, language)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	companies, err := scanCompanies(rows)
	return companies, true, err
}
