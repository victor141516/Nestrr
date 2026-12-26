// Package lists presents and fills the lists of the users.
package lists

import (
	"context"

	"github.com/victor141516/Nestrr/internal/catalog"
	"github.com/victor141516/Nestrr/internal/store"
	"github.com/victor141516/Nestrr/internal/tmdb"
)

type Service struct {
	Store   *store.Store
	TMDB    *tmdb.Client
	Catalog *catalog.Service
}

// Items returns a list and its titles in the current language of the user.
// What was stored when a title was added only shows if there is nothing better.
func (s *Service) Items(ctx context.Context, user store.User, listID int64, mediaType, sort, direction string) (store.MediaList, []store.MediaListItem, error) {
	list, err := s.Store.MediaListByID(ctx, user.ID, listID)
	if err != nil {
		return list, nil, err
	}
	items, err := s.Store.MediaListItems(ctx, user.ID, listID, mediaType, sort, direction)
	if err != nil {
		return list, nil, err
	}
	keys := make([]store.CatalogKey, len(items))
	for i, item := range items {
		keys[i] = store.CatalogKey{MediaType: item.MediaType, TMDBID: item.TMDBID}
	}
	snapshots, err := s.Catalog.Snapshots(ctx, user.Language, keys)
	if err != nil {
		return list, nil, err
	}
	for i, key := range keys {
		if snapshot, ok := snapshots[key]; ok {
			snapshot.AddedAt = items[i].AddedAt
			items[i] = snapshot
		}
	}
	s.Catalog.EnrichListItems(ctx, items)
	return list, items, nil
}

// Add adds a title. Without its details, they come from the catalogue.
func (s *Service) Add(ctx context.Context, user store.User, listID int64, item store.MediaListItem) error {
	if item.Title == "" {
		addedAt := item.AddedAt
		item, _ = s.Catalog.Snapshot(ctx, user.Language, store.CatalogKey{MediaType: item.MediaType, TMDBID: item.TMDBID})
		item.AddedAt = addedAt
	}
	_, _, err := s.Store.AddMediaListItem(ctx, user.ID, listID, item)
	return err
}
