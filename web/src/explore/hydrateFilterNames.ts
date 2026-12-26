import { entityCatalogs, type EntityKind } from "./entityCatalog";
import {
  cloneMovieFilters,
  type FilterOption,
  type MovieFilters,
} from "./movieFilters";

type EntityField =
  | "includeKeywords"
  | "excludeKeywords"
  | "includeCompanies"
  | "cast"
  | "directors";

const entityFields: Record<EntityKind, EntityField[]> = {
  keyword: ["includeKeywords", "excludeKeywords"],
  person: ["cast", "directors"],
  company: ["includeCompanies"],
};

/**
 * Looks up the names of filters that a URL gives only as identifiers. Each
 * kind of entity is applied as soon as it is known; filtering itself works
 * from the identifiers, so a failed lookup is not an error.
 */
export function hydrateFilterNames(
  filters: MovieFilters,
  signal: AbortSignal,
  apply: (rename: (filters: MovieFilters) => MovieFilters) => void,
) {
  for (const [kind, fields] of Object.entries(entityFields) as [
    EntityKind,
    EntityField[],
  ][]) {
    const unnamed = fields
      .flatMap((field): FilterOption[] => filters[field])
      .filter((option) => option.name === String(option.id));
    if (!unnamed.length) continue;
    entityCatalogs[kind]
      .resolve(
        unnamed.map((option) => option.id),
        signal,
      )
      .then((resolved) => {
        if (signal.aborted) return;
        const names = new Map(resolved.map(({ id, name }) => [id, name]));
        apply((source) => {
          const next = cloneMovieFilters(source);
          for (const field of fields)
            for (const option of next[field])
              option.name = names.get(option.id) || option.name;
          return next;
        });
      })
      .catch(() => {});
  }
}
