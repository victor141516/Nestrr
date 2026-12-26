package store

import (
	"context"
	"slices"
	"strings"
)

// maxListedIDs is how many identifiers one statement lists at most.
const maxListedIDs = 500

func placeholders(n int) string {
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}

func anySlice[T any](values []T) []any {
	args := make([]any, len(values))
	for i, value := range values {
		args[i] = value
	}
	return args
}

// queryIDs runs a query whose only column is an identifier.
func (s *Store) queryIDs(ctx context.Context, query string, args ...any) ([]int, error) {
	rows, err := s.DB.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := []int{}
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func uniquePositiveIDs(ids []int) []int {
	seen := map[int]bool{}
	return slices.DeleteFunc(slices.Clone(ids), func(id int) bool {
		skip := id <= 0 || seen[id]
		seen[id] = true
		return skip
	})
}

// inRequestedOrder arranges what the database returned like the request did.
func inRequestedOrder[T any](ids []int, values []T, idOf func(T) int) []T {
	byID := make(map[int]T, len(values))
	for _, value := range values {
		byID[idOf(value)] = value
	}
	ordered := make([]T, 0, len(values))
	for _, id := range ids {
		if value, ok := byID[id]; ok {
			ordered = append(ordered, value)
		}
	}
	return ordered
}

func groupByType(keys []CatalogKey) map[string][]int {
	grouped := map[string][]int{}
	for _, key := range keys {
		if validCatalogKey(key) {
			grouped[key.MediaType] = append(grouped[key.MediaType], key.TMDBID)
		}
	}
	for mediaType, ids := range grouped {
		grouped[mediaType] = uniquePositiveIDs(ids)
	}
	return grouped
}
