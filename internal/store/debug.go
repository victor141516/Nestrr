package store

import (
	"context"
	"fmt"
)

// DebugCounts returns the number of rows of each table.
func (s *Store) DebugCounts(ctx context.Context) (map[string]int, error) {
	out := map[string]int{}
	for _, t := range []string{"users", "metadata", "people", "media_credits", "person_searches", "person_search_results", "companies", "media_companies", "genres", "genre_names", "media_genres", "keywords", "media_keywords", "company_searches", "company_search_results", "external_ratings", "image_assets", "http_cache", "progress", "media_lists", "media_list_items", "torrent_associations", "catalog_media", "recommendation_candidates", "recommendation_discovery_cursors", "recommendation_runs"} {
		var n int
		if err := s.db.QueryRowContext(ctx, fmt.Sprintf("SELECT count(*) FROM %s", t)).Scan(&n); err != nil {
			return nil, err
		}
		out[t] = n
	}
	return out, nil
}
