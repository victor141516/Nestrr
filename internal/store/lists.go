package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

type MediaList struct {
	ID        int64  `json:"id"`
	SystemKey string `json:"systemKey,omitempty"`
	Name      string `json:"name"`
	Color     string `json:"color"`
	Icon      string `json:"icon"`
	ItemCount int    `json:"itemCount"`
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
}

type MediaListItem struct {
	MediaType           string  `json:"mediaType"`
	TMDBID              int     `json:"tmdbId"`
	Title               string  `json:"title"`
	OriginalTitle       string  `json:"originalTitle,omitempty"`
	Overview            string  `json:"overview,omitempty"`
	PosterPath          string  `json:"posterPath,omitempty"`
	ReleaseDate         string  `json:"releaseDate,omitempty"`
	VoteAverage         float64 `json:"voteAverage,omitempty"`
	VoteCount           int     `json:"voteCount,omitempty"`
	Popularity          float64 `json:"popularity,omitempty"`
	Runtime             int     `json:"runtime,omitempty"`
	RottenTomatoesScore *int    `json:"rottenTomatoesScore,omitempty"`
	AddedAt             string  `json:"addedAt,omitempty"`
}

type ListMembership struct {
	ListID    int64  `json:"listId"`
	SystemKey string `json:"systemKey,omitempty"`
	MediaType string `json:"mediaType"`
	TMDBID    int    `json:"tmdbId"`
	AddedAt   string `json:"addedAt"`
}

var systemLists = []struct{ Key, Name, Color, Icon string }{
	{"favorites", "Favorites", "coral", "heart"},
	{"watch-later", "Watch Later", "amber", "bookmark"},
	{"watched", "Watched", "teal", "checks"},
}

// ensureSystemLists creates the lists that every user has. It only writes the
// first time: this runs whenever lists are read.
func (s *Store) ensureSystemLists(ctx context.Context, userID int64) error {
	var existing int
	if err := s.DB.QueryRowContext(ctx, "SELECT count(*) FROM media_lists WHERE user_id=? AND system_key IS NOT NULL", userID).Scan(&existing); err != nil || existing == len(systemLists) {
		return err
	}
	stamp := now()
	for _, list := range systemLists {
		if _, err := s.exec(ctx, `INSERT INTO media_lists(user_id,system_key,name,color,icon,created_at,updated_at) SELECT ?,?,?,?,?,?,? WHERE NOT EXISTS(SELECT 1 FROM media_lists WHERE user_id=? AND system_key=?)`, userID, list.Key, list.Name, list.Color, list.Icon, stamp, stamp, userID, list.Key); err != nil {
			return err
		}
	}
	return nil
}

func scanMediaList(row scanner) (MediaList, error) {
	var list MediaList
	var key sql.NullString
	err := row.Scan(&list.ID, &key, &list.Name, &list.Color, &list.Icon, &list.ItemCount, &list.CreatedAt, &list.UpdatedAt)
	list.SystemKey = key.String
	return list, err
}

func (s *Store) MediaLists(ctx context.Context, userID int64) ([]MediaList, error) {
	if err := s.ensureSystemLists(ctx, userID); err != nil {
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT l.id,l.system_key,l.name,l.color,l.icon,count(i.tmdb_id),l.created_at,l.updated_at FROM media_lists l LEFT JOIN media_list_items i ON i.list_id=l.id WHERE l.user_id=? GROUP BY l.id ORDER BY CASE l.system_key WHEN 'favorites' THEN 0 WHEN 'watch-later' THEN 1 WHEN 'watched' THEN 2 ELSE 3 END,l.created_at`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	lists := []MediaList{}
	for rows.Next() {
		list, err := scanMediaList(rows)
		if err != nil {
			return nil, err
		}
		lists = append(lists, list)
	}
	return lists, rows.Err()
}

func (s *Store) MediaListByID(ctx context.Context, userID, listID int64) (MediaList, error) {
	return scanMediaList(s.DB.QueryRowContext(ctx, `SELECT l.id,l.system_key,l.name,l.color,l.icon,count(i.tmdb_id),l.created_at,l.updated_at FROM media_lists l LEFT JOIN media_list_items i ON i.list_id=l.id WHERE l.user_id=? AND l.id=? GROUP BY l.id`, userID, listID))
}

func (s *Store) SystemMediaList(ctx context.Context, userID int64, key string) (MediaList, error) {
	if err := s.ensureSystemLists(ctx, userID); err != nil {
		return MediaList{}, err
	}
	return scanMediaList(s.DB.QueryRowContext(ctx, `SELECT l.id,l.system_key,l.name,l.color,l.icon,count(i.tmdb_id),l.created_at,l.updated_at FROM media_lists l LEFT JOIN media_list_items i ON i.list_id=l.id WHERE l.user_id=? AND l.system_key=? GROUP BY l.id`, userID, key))
}

func (s *Store) CreateMediaList(ctx context.Context, userID int64, name string) (MediaList, error) {
	stamp := now()
	res, err := s.exec(ctx, `INSERT INTO media_lists(user_id,name,color,icon,created_at,updated_at) VALUES(?,?,?,?,?,?)`, userID, name, "violet", "list", stamp, stamp)
	if err != nil {
		return MediaList{}, err
	}
	id, _ := res.LastInsertId()
	return s.MediaListByID(ctx, userID, id)
}

func (s *Store) RenameMediaList(ctx context.Context, userID, listID int64, name string) (MediaList, error) {
	if err := s.execOne(ctx, `UPDATE media_lists SET name=?,updated_at=? WHERE id=? AND user_id=? AND system_key IS NULL`, name, now(), listID, userID); err != nil {
		return MediaList{}, err
	}
	return s.MediaListByID(ctx, userID, listID)
}

func (s *Store) DeleteMediaList(ctx context.Context, userID, listID int64) error {
	return s.execOne(ctx, `DELETE FROM media_lists WHERE id=? AND user_id=? AND system_key IS NULL`, listID, userID)
}

// AddMediaListItem adds a title, or refreshes the snapshot of one that is
// already in the list, which keeps the date it was added. It reports whether
// the title is new and that date.
func (s *Store) AddMediaListItem(ctx context.Context, userID, listID int64, item MediaListItem) (added bool, addedAt string, err error) {
	if _, err = s.MediaListByID(ctx, userID, listID); err != nil {
		return false, "", err
	}
	tx, err := s.beginWrite(ctx)
	if err != nil {
		return false, "", err
	}
	defer tx.Rollback()
	err = tx.QueryRowContext(ctx, "SELECT added_at FROM media_list_items WHERE list_id=? AND media_type=? AND tmdb_id=?", listID, item.MediaType, item.TMDBID).Scan(&addedAt)
	if errors.Is(err, sql.ErrNoRows) {
		added, addedAt = true, item.AddedAt
		if addedAt == "" {
			addedAt = now()
		}
	} else if err != nil {
		return false, "", err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO media_list_items(list_id,media_type,tmdb_id,title,original_title,overview,poster_path,release_date,vote_average,vote_count,popularity,runtime,added_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?) ON CONFLICT(list_id,media_type,tmdb_id) DO UPDATE SET title=excluded.title,original_title=excluded.original_title,overview=excluded.overview,poster_path=excluded.poster_path,release_date=excluded.release_date,vote_average=excluded.vote_average,vote_count=excluded.vote_count,popularity=excluded.popularity,runtime=excluded.runtime`, listID, item.MediaType, item.TMDBID, item.Title, item.OriginalTitle, item.Overview, item.PosterPath, item.ReleaseDate, item.VoteAverage, item.VoteCount, item.Popularity, item.Runtime, addedAt); err != nil {
		return false, "", err
	}
	return added, addedAt, tx.Commit()
}

func (s *Store) RemoveMediaListItem(ctx context.Context, userID, listID int64, mediaType string, tmdbID int) error {
	return s.execOne(ctx, `DELETE FROM media_list_items WHERE list_id=? AND media_type=? AND tmdb_id=? AND EXISTS(SELECT 1 FROM media_lists WHERE id=? AND user_id=?)`, listID, mediaType, tmdbID, listID, userID)
}

func (s *Store) SetSystemListMembership(ctx context.Context, userID int64, key string, item MediaListItem, present bool) error {
	list, err := s.SystemMediaList(ctx, userID, key)
	if err != nil {
		return err
	}
	if present {
		_, _, err = s.AddMediaListItem(ctx, userID, list.ID, item)
		return err
	}
	err = s.RemoveMediaListItem(ctx, userID, list.ID, item.MediaType, item.TMDBID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	return err
}

func (s *Store) ListMemberships(ctx context.Context, userID int64) ([]ListMembership, error) {
	if err := s.ensureSystemLists(ctx, userID); err != nil {
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT i.list_id,l.system_key,i.media_type,i.tmdb_id,i.added_at FROM media_list_items i JOIN media_lists l ON l.id=i.list_id WHERE l.user_id=? ORDER BY i.added_at DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []ListMembership{}
	for rows.Next() {
		var item ListMembership
		var key sql.NullString
		if err := rows.Scan(&item.ListID, &key, &item.MediaType, &item.TMDBID, &item.AddedAt); err != nil {
			return nil, err
		}
		item.SystemKey = key.String
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) MediaListItems(ctx context.Context, userID, listID int64, mediaType, sortBy, direction string) ([]MediaListItem, error) {
	if _, err := s.MediaListByID(ctx, userID, listID); err != nil {
		return nil, err
	}
	columns := map[string]string{"addedAt": "added_at", "title": "title COLLATE NOCASE", "releaseDate": "release_date", "rating": "CASE WHEN vote_count>=100 THEN vote_average ELSE -1 END", "popularity": "popularity", "runtime": "runtime"}
	column := columns[sortBy]
	if column == "" {
		column = "added_at"
	}
	order := "DESC"
	if strings.EqualFold(direction, "asc") {
		order = "ASC"
	}
	query := `SELECT media_type,tmdb_id,title,original_title,overview,poster_path,release_date,vote_average,vote_count,popularity,runtime,added_at FROM media_list_items WHERE list_id=?`
	args := []any{listID}
	if mediaType == "movie" || mediaType == "tv" {
		query += " AND media_type=?"
		args = append(args, mediaType)
	}
	query += " ORDER BY " + column + " " + order + ",added_at DESC"
	rows, err := s.DB.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []MediaListItem{}
	for rows.Next() {
		var item MediaListItem
		if err := rows.Scan(&item.MediaType, &item.TMDBID, &item.Title, &item.OriginalTitle, &item.Overview, &item.PosterPath, &item.ReleaseDate, &item.VoteAverage, &item.VoteCount, &item.Popularity, &item.Runtime, &item.AddedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}
