import type { CatalogMediaType } from "../media/mediaType";
import { normalizeMovieFilters, type MovieFilters } from "./movieFilters";

export function discoverParams(
  filters: MovieFilters,
  language: string,
  page = 1,
  kind: CatalogMediaType = "movie",
  sortBy = "popularity.desc",
) {
  const normalized = normalizeMovieFilters(filters);
  const params = new URLSearchParams({
    language,
    page: String(page),
    include_adult: "false",
    sort_by: sortBy,
  });
  if (kind === "movie") params.set("include_video", "false");
  const dateKey = kind === "movie" ? "primary_release_date" : "first_air_date";
  if (normalized.yearMin !== null)
    params.set(`${dateKey}.gte`, `${normalized.yearMin}-01-01`);
  if (normalized.yearMax !== null)
    params.set(`${dateKey}.lte`, `${normalized.yearMax}-12-31`);
  if (normalized.ratingMin !== null)
    params.set("vote_average.gte", String(normalized.ratingMin));
  if (normalized.ratingMax !== null)
    params.set("vote_average.lte", String(normalized.ratingMax));
  if (kind === "movie" && normalized.runtimeMin !== null)
    params.set("with_runtime.gte", String(normalized.runtimeMin));
  if (kind === "movie" && normalized.runtimeMax !== null)
    params.set("with_runtime.lte", String(normalized.runtimeMax));
  if (normalized.includeGenres.length)
    params.set("with_genres", normalized.includeGenres.join(","));
  if (normalized.excludeGenres.length)
    params.set("without_genres", normalized.excludeGenres.join(","));
  if (normalized.includeKeywords.length)
    params.set(
      "with_keywords",
      normalized.includeKeywords.map((keyword) => keyword.id).join(","),
    );
  if (normalized.excludeKeywords.length)
    params.set(
      "without_keywords",
      normalized.excludeKeywords.map((keyword) => keyword.id).join(","),
    );
  if (normalized.includeCompanies.length)
    params.set(
      "with_companies",
      normalized.includeCompanies.map((company) => company.id).join(","),
    );
  if (kind === "movie" && normalized.cast.length)
    params.set(
      "with_cast",
      normalized.cast.map((person) => person.id).join(","),
    );
  if (kind === "movie" && normalized.directors.length)
    params.set(
      "directors",
      normalized.directors.map((person) => person.id).join(","),
    );
  if (normalized.productionCountries.length) {
    const countryCodes = [
      ...new Set(
        normalized.productionCountries
          .flatMap((value) => value.split("|"))
          .filter(Boolean),
      ),
    ];
    params.set("with_origin_country", countryCodes.join("|"));
  }
  return params;
}
