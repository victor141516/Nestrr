package store

import (
	"context"
	"database/sql"
	"errors"
)

type RecommendationSeed struct {
	UserID int64
	CatalogKey
	Weight float64
}

type RecommendationRunRecord struct {
	ID         int64
	State      string
	Payload    []byte
	StartedAt  string
	UpdatedAt  string
	FinishedAt string
}

func (s *Store) AddRecommendationCandidates(ctx context.Context, keys []CatalogKey) (int, error) {
	tx, err := s.beginWrite(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	stamp := now()
	added := 0
	seen := map[CatalogKey]bool{}
	for _, key := range keys {
		if !validCatalogKey(key) || seen[key] {
			continue
		}
		seen[key] = true
		result, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO recommendation_candidates(media_type,tmdb_id,status,attempts,last_error,discovered_at,updated_at)
			SELECT ?,?,'pending',0,'',?,? WHERE NOT EXISTS(SELECT 1 FROM catalog_media WHERE media_type=? AND tmdb_id=?)`, key.MediaType, key.TMDBID, stamp, stamp, key.MediaType, key.TMDBID)
		if err != nil {
			return 0, err
		}
		if count, _ := result.RowsAffected(); count > 0 {
			added++
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return added, nil
}

func (s *Store) PendingRecommendationCandidates(ctx context.Context) ([]CatalogKey, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT media_type,tmdb_id FROM recommendation_candidates
		WHERE status IN ('pending','failed') AND attempts<4 ORDER BY discovered_at,media_type,tmdb_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	keys := []CatalogKey{}
	for rows.Next() {
		var key CatalogKey
		if err := rows.Scan(&key.MediaType, &key.TMDBID); err != nil {
			return nil, err
		}
		keys = append(keys, key)
	}
	return keys, rows.Err()
}

func (s *Store) StartRecommendationCandidate(ctx context.Context, key CatalogKey) error {
	result, err := s.exec(ctx, `UPDATE recommendation_candidates SET status='processing',attempts=attempts+1,last_error='',updated_at=? WHERE media_type=? AND tmdb_id=?`, now(), key.MediaType, key.TMDBID)
	if err != nil {
		return err
	}
	if changed, _ := result.RowsAffected(); changed == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (s *Store) FailRecommendationCandidate(ctx context.Context, key CatalogKey, failure string) error {
	_, err := s.exec(ctx, `UPDATE recommendation_candidates SET status='failed',last_error=?,updated_at=? WHERE media_type=? AND tmdb_id=?`, failure, now(), key.MediaType, key.TMDBID)
	return err
}

func (s *Store) ResetRecommendationCandidates(ctx context.Context) error {
	_, err := s.exec(ctx, `UPDATE recommendation_candidates SET status='pending',attempts=CASE WHEN attempts>=4 THEN 0 ELSE attempts END,updated_at=? WHERE status IN ('processing','failed')`, now())
	return err
}

func (s *Store) RecommendationCandidateCounts(ctx context.Context) (map[string]int, error) {
	counts := map[string]int{"pending": 0, "processing": 0, "failed": 0}
	rows, err := s.db.QueryContext(ctx, "SELECT status,count(*) FROM recommendation_candidates GROUP BY status")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var status string
		var count int
		if err := rows.Scan(&status, &count); err != nil {
			return nil, err
		}
		counts[status] = count
	}
	return counts, rows.Err()
}

// discoverySort is how titles are discovered. It is part of the key of a cursor,
// since a page means nothing in another order.
const discoverySort = "popularity.desc"

// RecommendationDiscoveryPage returns the next page to look at, from 1.
func (s *Store) RecommendationDiscoveryPage(ctx context.Context, mediaType, signalType string, signalID int) (int, error) {
	var page int
	err := s.db.QueryRowContext(ctx, `SELECT next_page FROM recommendation_discovery_cursors WHERE media_type=? AND signal_type=? AND signal_id=? AND sort_by=?`, mediaType, signalType, signalID, discoverySort).Scan(&page)
	if errors.Is(err, sql.ErrNoRows) {
		return 1, nil
	}
	return page, err
}

func (s *Store) SetRecommendationDiscoveryPage(ctx context.Context, mediaType, signalType string, signalID, nextPage int) error {
	_, err := s.exec(ctx, `INSERT INTO recommendation_discovery_cursors(media_type,signal_type,signal_id,sort_by,next_page,updated_at)
		VALUES(?,?,?,?,?,?) ON CONFLICT(media_type,signal_type,signal_id,sort_by) DO UPDATE SET next_page=excluded.next_page,updated_at=excluded.updated_at`, mediaType, signalType, signalID, discoverySort, nextPage, now())
	return err
}

func (s *Store) RecommendationSeeds(ctx context.Context, userID int64) ([]RecommendationSeed, error) {
	listFilter, progressFilter, episodeProgressFilter := "", "", ""
	args := []any{}
	if userID > 0 {
		listFilter = " AND l.user_id=?"
		progressFilter = " AND p.user_id=?"
		episodeProgressFilter = " AND p.user_id=?"
		args = append(args, userID, userID, userID)
	}
	query := `SELECT user_id,media_type,tmdb_id,SUM(weight) FROM (
		SELECT l.user_id,i.media_type,i.tmdb_id,CASE l.system_key WHEN 'favorites' THEN 5.0 ELSE 2.0 END AS weight
		FROM media_lists l JOIN media_list_items i ON i.list_id=l.id
		WHERE l.system_key IN ('favorites','watched')` + listFilter + `
		UNION ALL
		SELECT p.user_id,CASE p.media_type WHEN 'show' THEN 'tv' ELSE p.media_type END,p.tmdb_id,2.0
		FROM progress p WHERE p.watched=1 AND p.media_type IN ('movie','tv','show')` + progressFilter + `
		UNION ALL
		SELECT p.user_id,'tv',p.show_tmdb_id,2.0
		FROM progress p WHERE p.watched=1 AND p.media_type='episode' AND p.show_tmdb_id>0` + episodeProgressFilter + `
		GROUP BY p.user_id,p.show_tmdb_id
	) GROUP BY user_id,media_type,tmdb_id`
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	seeds := []RecommendationSeed{}
	for rows.Next() {
		var seed RecommendationSeed
		if err := rows.Scan(&seed.UserID, &seed.MediaType, &seed.TMDBID, &seed.Weight); err != nil {
			return nil, err
		}
		if validCatalogKey(seed.CatalogKey) {
			seeds = append(seeds, seed)
		}
	}
	return seeds, rows.Err()
}

func (s *Store) CreateRecommendationRun(ctx context.Context, state string, payload []byte) (int64, error) {
	stamp := now()
	result, err := s.exec(ctx, `INSERT INTO recommendation_runs(state,payload,started_at,updated_at) VALUES(?,?,?,?)`, state, payload, stamp, stamp)
	if err != nil {
		return 0, err
	}
	return result.LastInsertId()
}

func (s *Store) UpdateRecommendationRun(ctx context.Context, id int64, state string, payload []byte, finished bool) error {
	stamp := now()
	var finishedAt any
	if finished {
		finishedAt = stamp
	}
	_, err := s.exec(ctx, `UPDATE recommendation_runs SET state=?,payload=?,updated_at=?,finished_at=COALESCE(?,finished_at) WHERE id=?`, state, payload, stamp, finishedAt, id)
	return err
}

func (s *Store) LatestRecommendationRun(ctx context.Context) (RecommendationRunRecord, error) {
	var record RecommendationRunRecord
	var finished sql.NullString
	err := s.db.QueryRowContext(ctx, `SELECT id,state,payload,started_at,updated_at,finished_at FROM recommendation_runs ORDER BY id DESC LIMIT 1`).Scan(&record.ID, &record.State, &record.Payload, &record.StartedAt, &record.UpdatedAt, &finished)
	if finished.Valid {
		record.FinishedAt = finished.String
	}
	return record, err
}
