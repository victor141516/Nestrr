package store

import "context"

func (s *Store) PutImageAsset(ctx context.Context, sourceURL, localName, contentType string) error {
	_, err := s.exec(ctx, `INSERT INTO image_assets(source_url,local_name,content_type,fetched_at)
		VALUES(?,?,?,?) ON CONFLICT(source_url) DO UPDATE SET local_name=excluded.local_name,
		content_type=excluded.content_type,fetched_at=excluded.fetched_at`, sourceURL, localName, contentType, now())
	return err
}

func (s *Store) ImageAsset(ctx context.Context, sourceURL string) (string, string, error) {
	var name, contentType string
	err := s.DB.QueryRowContext(ctx, "SELECT local_name,content_type FROM image_assets WHERE source_url=?", sourceURL).Scan(&name, &contentType)
	return name, contentType, err
}
