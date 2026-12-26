package store

import "context"

func (s *Store) PutImageAsset(ctx context.Context, sourceURL, localName, contentType string) error {
	_, err := s.exec(ctx, `INSERT INTO image_assets(source_url,local_name,content_type,fetched_at)
		VALUES(?,?,?,?) ON CONFLICT(source_url) DO UPDATE SET local_name=excluded.local_name,
		content_type=excluded.content_type,fetched_at=excluded.fetched_at`, sourceURL, localName, contentType, now())
	return err
}
