package store

import "context"

type TorrentAssociation struct {
	InfoHash string
	Category string
}

func (s *Store) AssociateTorrent(ctx context.Context, userID int64, kind string, id int, hash, category string) error {
	_, err := s.exec(ctx, "INSERT OR IGNORE INTO torrent_associations(user_id,media_type,tmdb_id,info_hash,category,created_at) VALUES(?,?,?,?,?,?)", userID, kind, id, hash, category, now())
	return err
}

func (s *Store) TorrentAssociations(ctx context.Context, userID int64, kind string, id int) ([]TorrentAssociation, error) {
	alias := kind
	if kind == "show" {
		alias = "tv"
	} else if kind == "tv" {
		alias = "show"
	}
	rows, err := s.db.QueryContext(ctx, `
SELECT info_hash, category
FROM torrent_associations
WHERE user_id=? AND tmdb_id=? AND media_type IN (?,?)
ORDER BY created_at DESC, rowid DESC`, userID, id, kind, alias)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	associations := []TorrentAssociation{}
	for rows.Next() {
		var association TorrentAssociation
		if err := rows.Scan(&association.InfoHash, &association.Category); err != nil {
			return nil, err
		}
		associations = append(associations, association)
	}
	return associations, rows.Err()
}
