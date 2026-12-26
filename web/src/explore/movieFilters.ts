import type { CatalogMediaType } from "../media/mediaType";

export type MovieFilters = {
  yearMin: number | null;
  yearMax: number | null;
  ratingMin: number | null;
  ratingMax: number | null;
  rottenTomatoesMin: number | null;
  rottenTomatoesMax: number | null;
  runtimeMin: number | null;
  runtimeMax: number | null;
  includeGenres: number[];
  excludeGenres: number[];
  includeKeywords: KeywordOption[];
  excludeKeywords: KeywordOption[];
  includeCompanies: FilterOption[];
  cast: PersonOption[];
  directors: PersonOption[];
  productionCountries: string[];
  ageMin: number | null;
  ageMax: number | null;
};

export type FilterOption = { id: number; name: string };
export type KeywordOption = FilterOption;
export type PersonOption = FilterOption & {
  profilePath?: string;
  knownForDepartment?: string;
};
export function createMovieFilters(): MovieFilters {
  return {
    yearMin: null,
    yearMax: null,
    ratingMin: null,
    ratingMax: null,
    rottenTomatoesMin: null,
    rottenTomatoesMax: null,
    runtimeMin: null,
    runtimeMax: null,
    includeGenres: [],
    excludeGenres: [],
    includeKeywords: [],
    excludeKeywords: [],
    includeCompanies: [],
    cast: [],
    directors: [],
    productionCountries: [],
    ageMin: null,
    ageMax: null,
  };
}

export function cloneMovieFilters(filters: MovieFilters): MovieFilters {
  return {
    ...filters,
    includeGenres: [...filters.includeGenres],
    excludeGenres: [...filters.excludeGenres],
    includeKeywords: filters.includeKeywords.map((keyword) => ({ ...keyword })),
    excludeKeywords: filters.excludeKeywords.map((keyword) => ({ ...keyword })),
    includeCompanies: filters.includeCompanies.map((company) => ({
      ...company,
    })),
    cast: filters.cast.map((person) => ({ ...person })),
    directors: filters.directors.map((person) => ({ ...person })),
    productionCountries: [...filters.productionCountries],
  };
}

function orderedRange(
  min: number | null,
  max: number | null,
): [number | null, number | null] {
  if (min !== null && max !== null && min > max) return [max, min];
  return [min, max];
}

export function normalizeMovieFilters(filters: MovieFilters): MovieFilters {
  const copy = cloneMovieFilters(filters);
  [copy.yearMin, copy.yearMax] = orderedRange(copy.yearMin, copy.yearMax);
  [copy.ratingMin, copy.ratingMax] = orderedRange(
    copy.ratingMin,
    copy.ratingMax,
  );
  [copy.rottenTomatoesMin, copy.rottenTomatoesMax] = orderedRange(
    copy.rottenTomatoesMin,
    copy.rottenTomatoesMax,
  );
  [copy.runtimeMin, copy.runtimeMax] = orderedRange(
    copy.runtimeMin,
    copy.runtimeMax,
  );
  [copy.ageMin, copy.ageMax] = orderedRange(copy.ageMin, copy.ageMax);
  copy.ratingMin =
    copy.ratingMin === null ? null : Math.max(0, Math.min(10, copy.ratingMin));
  copy.ratingMax =
    copy.ratingMax === null ? null : Math.max(0, Math.min(10, copy.ratingMax));
  copy.rottenTomatoesMin =
    copy.rottenTomatoesMin === null
      ? null
      : Math.max(0, Math.min(100, copy.rottenTomatoesMin));
  copy.rottenTomatoesMax =
    copy.rottenTomatoesMax === null
      ? null
      : Math.max(0, Math.min(100, copy.rottenTomatoesMax));
  copy.runtimeMin =
    copy.runtimeMin === null ? null : Math.max(0, copy.runtimeMin);
  copy.runtimeMax =
    copy.runtimeMax === null ? null : Math.max(0, copy.runtimeMax);
  copy.ageMin =
    copy.ageMin === null ? null : Math.max(0, Math.min(18, copy.ageMin));
  copy.ageMax =
    copy.ageMax === null ? null : Math.max(0, Math.min(18, copy.ageMax));
  if (copy.yearMin !== null && copy.yearMin <= 1870) copy.yearMin = null;
  if (copy.yearMax !== null && copy.yearMax >= new Date().getFullYear() + 5)
    copy.yearMax = null;
  if (copy.ratingMin !== null && copy.ratingMin <= 0) copy.ratingMin = null;
  if (copy.ratingMax !== null && copy.ratingMax >= 10) copy.ratingMax = null;
  if (copy.rottenTomatoesMin !== null && copy.rottenTomatoesMin <= 0)
    copy.rottenTomatoesMin = null;
  if (copy.rottenTomatoesMax !== null && copy.rottenTomatoesMax >= 100)
    copy.rottenTomatoesMax = null;
  if (copy.runtimeMin !== null && copy.runtimeMin <= 0) copy.runtimeMin = null;
  if (copy.runtimeMax !== null && copy.runtimeMax >= 600)
    copy.runtimeMax = null;
  if (copy.ageMin !== null && copy.ageMin <= 0) copy.ageMin = null;
  if (copy.ageMax !== null && copy.ageMax >= 18) copy.ageMax = null;
  copy.includeGenres = [...new Set(copy.includeGenres)].filter(
    (id) => !copy.excludeGenres.includes(id),
  );
  copy.excludeGenres = [...new Set(copy.excludeGenres)];
  const normalizeKeywords = (keywords: KeywordOption[]) => {
    const seen = new Set<number>();
    return keywords
      .map((keyword) => ({
        id: Number(keyword.id),
        name: String(keyword.name || keyword.id).trim(),
      }))
      .filter((keyword) => {
        if (
          !Number.isInteger(keyword.id) ||
          keyword.id <= 0 ||
          seen.has(keyword.id)
        )
          return false;
        seen.add(keyword.id);
        return true;
      });
  };
  copy.excludeKeywords = normalizeKeywords(copy.excludeKeywords);
  const excludedKeywordIDs = new Set(
    copy.excludeKeywords.map((keyword) => keyword.id),
  );
  copy.includeKeywords = normalizeKeywords(copy.includeKeywords).filter(
    (keyword) => !excludedKeywordIDs.has(keyword.id),
  );
  copy.includeCompanies = normalizeKeywords(copy.includeCompanies);
  copy.cast = normalizeKeywords(copy.cast);
  copy.directors = normalizeKeywords(copy.directors);
  copy.productionCountries = [
    ...new Set(copy.productionCountries.filter(Boolean)),
  ];
  return copy;
}

export function activeMovieFilterCount(filters: MovieFilters | null) {
  if (!filters) return 0;
  return (
    Number(filters.yearMin !== null || filters.yearMax !== null) +
    Number(filters.ratingMin !== null || filters.ratingMax !== null) +
    Number(
      filters.rottenTomatoesMin !== null || filters.rottenTomatoesMax !== null,
    ) +
    Number(filters.runtimeMin !== null || filters.runtimeMax !== null) +
    Number(filters.includeGenres.length > 0) +
    Number(filters.excludeGenres.length > 0) +
    Number(filters.includeKeywords.length > 0) +
    Number(filters.excludeKeywords.length > 0) +
    Number(filters.includeCompanies.length > 0) +
    Number(filters.cast.length > 0) +
    Number(filters.directors.length > 0) +
    Number(filters.productionCountries.length > 0) +
    Number(filters.ageMin !== null || filters.ageMax !== null)
  );
}

export function matchesRottenTomatoes(
  score: unknown,
  filters: MovieFilters,
): boolean {
  if (filters.rottenTomatoesMin === null && filters.rottenTomatoesMax === null)
    return true;
  const value = Number(score);
  if (!Number.isFinite(value)) return false;
  if (filters.rottenTomatoesMin !== null && value < filters.rottenTomatoesMin)
    return false;
  if (filters.rottenTomatoesMax !== null && value > filters.rottenTomatoesMax)
    return false;
  return true;
}

export function matchesAge(age: number | null, filters: MovieFilters) {
  if (age === null) return true;
  return (
    (filters.ageMin === null || age >= filters.ageMin) &&
    (filters.ageMax === null || age <= filters.ageMax)
  );
}

export function genreState(filters: MovieFilters, genreID: number) {
  if (filters.includeGenres.includes(genreID)) return "include";
  if (filters.excludeGenres.includes(genreID)) return "exclude";
  return "neutral";
}

export function cycleGenre(
  filters: MovieFilters,
  genreID: number,
): MovieFilters {
  const copy = cloneMovieFilters(filters);
  const state = genreState(copy, genreID);
  copy.includeGenres = copy.includeGenres.filter((id) => id !== genreID);
  copy.excludeGenres = copy.excludeGenres.filter((id) => id !== genreID);
  if (state === "neutral") copy.includeGenres.push(genreID);
  if (state === "include") copy.excludeGenres.push(genreID);
  return copy;
}

/** Drops what does not carry over from one media type to another. */
export function filtersForKind(
  filters: MovieFilters,
  kind: CatalogMediaType,
  previousKind: CatalogMediaType,
): MovieFilters {
  const next = cloneMovieFilters(filters);
  if (kind === "tv") {
    next.runtimeMin = null;
    next.runtimeMax = null;
    next.cast = [];
    next.directors = [];
    next.includeCompanies = [];
  }
  if (kind !== previousKind) {
    // TMDB assigns different genre IDs to movies and TV. Keeping the old IDs
    // produces invalid chips and empty results after changing media type.
    next.includeGenres = [];
    next.excludeGenres = [];
  }
  return next;
}
