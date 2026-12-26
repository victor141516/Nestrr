import type { CatalogMediaType } from "../media/mediaType";
import { t } from "../shared/i18n";
import {
  cloneMovieFilters,
  createMovieFilters,
  type FilterOption,
  type MovieFilters,
} from "./movieFilters";

export type FilterChipContext = {
  kind: CatalogMediaType;
  rottenTomatoesEnabled: boolean;
  genreName: (id: number) => string;
  countryName: (value: string) => string;
};

type FilterGroup = {
  group: string;
  fields: (keyof MovieFilters)[];
  /** Only called when at least one of the fields is set. */
  label: (filters: MovieFilters, context: FilterChipContext) => string;
  applies?: (context: FilterChipContext) => boolean;
};

const names = (options: FilterOption[]) =>
  options.map((option) => option.name).join(", ");

const filterGroups: FilterGroup[] = [
  {
    group: "year",
    fields: ["yearMin", "yearMax"],
    label: ({ yearMin, yearMax }) =>
      `${t("releaseYear")}: ${yearMin ?? 1870}–${yearMax ?? new Date().getFullYear() + 5}`,
  },
  {
    group: "rating",
    fields: ["ratingMin", "ratingMax"],
    label: ({ ratingMin, ratingMax }) =>
      `TMDB: ${ratingMin ?? 0}–${ratingMax ?? 10}`,
  },
  {
    group: "rottenTomatoes",
    fields: ["rottenTomatoesMin", "rottenTomatoesMax"],
    applies: (context) => context.rottenTomatoesEnabled,
    label: ({ rottenTomatoesMin, rottenTomatoesMax }) =>
      `${t("rottenTomatoes")}: ${rottenTomatoesMin ?? 0}–${rottenTomatoesMax ?? 100}%`,
  },
  {
    group: "runtime",
    fields: ["runtimeMin", "runtimeMax"],
    applies: (context) => context.kind === "movie",
    label: ({ runtimeMin, runtimeMax }) =>
      `${t("runtime")}: ${runtimeMin ?? 0}–${runtimeMax ?? 600} ${t("minutes")}`,
  },
  {
    group: "age",
    fields: ["ageMin", "ageMax"],
    label: ({ ageMin, ageMax }) =>
      `${t("ageRating")}: ${ageMin ?? 0}–${ageMax ?? 18}`,
  },
  {
    group: "includeGenres",
    fields: ["includeGenres"],
    label: ({ includeGenres }, { genreName }) =>
      `+ ${includeGenres.map(genreName).join(", ")}`,
  },
  {
    group: "excludeGenres",
    fields: ["excludeGenres"],
    label: ({ excludeGenres }, { genreName }) =>
      `− ${excludeGenres.map(genreName).join(", ")}`,
  },
  {
    group: "includeKeywords",
    fields: ["includeKeywords"],
    label: ({ includeKeywords }) => `+ ${names(includeKeywords)}`,
  },
  {
    group: "excludeKeywords",
    fields: ["excludeKeywords"],
    label: ({ excludeKeywords }) => `− ${names(excludeKeywords)}`,
  },
  {
    group: "company",
    fields: ["includeCompanies"],
    label: ({ includeCompanies }) =>
      `${t("productionCompanies")}: ${names(includeCompanies)}`,
  },
  {
    group: "country",
    fields: ["productionCountries"],
    label: ({ productionCountries }, { countryName }) =>
      `${t("productionCountry")}: ${productionCountries.map(countryName).join(", ")}`,
  },
  {
    group: "cast",
    fields: ["cast"],
    label: ({ cast }) => `${t("cast")}: ${names(cast)}`,
  },
  {
    group: "directors",
    fields: ["directors"],
    label: ({ directors }) => `${t("directors")}: ${names(directors)}`,
  },
];

function isSet(value: MovieFilters[keyof MovieFilters]) {
  return Array.isArray(value) ? value.length > 0 : value !== null;
}

export function filterChips(
  filters: MovieFilters | null,
  context: FilterChipContext,
): { group: string; label: string }[] {
  if (!filters) return [];
  return filterGroups
    .filter(
      ({ fields, applies }) =>
        fields.some((field) => isSet(filters[field])) &&
        (!applies || applies(context)),
    )
    .map(({ group, label }) => ({ group, label: label(filters, context) }));
}

export function withoutFilterGroup(
  filters: MovieFilters,
  group: string,
): MovieFilters {
  const fields = filterGroups.find((item) => item.group === group)?.fields;
  const unset = createMovieFilters();
  return Object.assign(
    cloneMovieFilters(filters),
    Object.fromEntries((fields || []).map((field) => [field, unset[field]])),
  );
}
