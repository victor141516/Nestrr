import type { ExploreURLState } from "./discoverState";
import type { ExploreResultSet } from "./exploreSources";

const cachedSearches = 12;

const ids = (options: { id: number }[]) => options.map((option) => option.id);

/** Names are left out: they may be hydrated after the search has started. */
export function resultCacheKey(state: ExploreURLState, language: string) {
  const { filters } = state;
  return JSON.stringify({
    kind: state.kind,
    query: state.query.trim(),
    downloaded: state.downloaded,
    filters: filters && {
      ...filters,
      includeKeywords: ids(filters.includeKeywords),
      excludeKeywords: ids(filters.excludeKeywords),
      includeCompanies: ids(filters.includeCompanies),
      cast: ids(filters.cast),
      directors: ids(filters.directors),
    },
    sort: state.sort,
    language,
  });
}

/** Remembers the most recently used searches. Result sets are never mutated. */
export function createResultCache(limit = cachedSearches) {
  const results = new Map<string, ExploreResultSet>();

  function set(key: string, result: ExploreResultSet) {
    results.delete(key);
    results.set(key, result);
    if (results.size > limit) results.delete(results.keys().next().value!);
  }

  function get(key: string) {
    const result = results.get(key);
    if (result) set(key, result);
    return result;
  }

  return { get, set };
}
