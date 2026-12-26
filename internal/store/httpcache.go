package store

import (
	"context"
	"time"
)

type CacheEntry struct {
	Status               int
	ContentType          string
	Body                 []byte
	FetchedAt, ExpiresAt time.Time
}

func (s *Store) GetCache(ctx context.Context, key string) (CacheEntry, error) {
	var e CacheEntry
	var f, x string
	err := s.DB.QueryRowContext(ctx, "SELECT status,content_type,body,fetched_at,expires_at FROM http_cache WHERE cache_key=?", key).Scan(&e.Status, &e.ContentType, &e.Body, &f, &x)
	e.FetchedAt, _ = time.Parse(time.RFC3339Nano, f)
	e.ExpiresAt, _ = time.Parse(time.RFC3339Nano, x)
	return e, err
}

func (s *Store) PutCache(ctx context.Context, key string, e CacheEntry) error {
	_, err := s.exec(ctx, "INSERT INTO http_cache(cache_key,status,content_type,body,fetched_at,expires_at) VALUES(?,?,?,?,?,?) ON CONFLICT(cache_key) DO UPDATE SET status=excluded.status,content_type=excluded.content_type,body=excluded.body,fetched_at=excluded.fetched_at,expires_at=excluded.expires_at", key, e.Status, e.ContentType, e.Body, e.FetchedAt.Format(time.RFC3339Nano), e.ExpiresAt.Format(time.RFC3339Nano))
	return err
}
