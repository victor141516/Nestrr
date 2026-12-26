import { api } from "../shared/api/http";
import type { FilterOption } from "./movieFilters";

type CatalogOptions = {
  path: string;
  /** Suggestions arrive in two phases, the quicker one first. */
  phases: [string, string];
  /** Which phase describes an entity found by both. */
  preferLater?: boolean;
};

function mergeById(
  first: FilterOption[],
  second: FilterOption[],
  preferLater: boolean,
) {
  const merged = new Map<number, FilterOption>();
  for (const option of [...first, ...second])
    if (preferLater || !merged.has(option.id)) merged.set(option.id, option);
  return [...merged.values()];
}

/** Searches one kind of TMDB entity that titles can be filtered by. */
export function entityCatalog({ path, phases, preferLater }: CatalogOptions) {
  async function request(params: string, signal?: AbortSignal) {
    const response = await api<{ results?: FilterOption[] }>(
      `/${path}/search?${params}`,
      { signal },
    );
    return response.results || [];
  }

  const search = (query: string, phase: string, signal: AbortSignal) =>
    request(`${new URLSearchParams({ q: query, phase, limit: "12" })}`, signal);

  async function suggest(
    query: string,
    signal: AbortSignal,
    publish: (options: FilterOption[]) => void,
  ) {
    const first = await search(query, phases[0], signal);
    publish(first);
    const second = await search(query, phases[1], signal);
    publish(mergeById(first, second, Boolean(preferLater)));
  }

  /** Finds the names of entities known only by their identifiers. */
  async function resolve(ids: number[], signal?: AbortSignal) {
    const unique = new Set(ids.filter((id) => Number.isInteger(id) && id > 0));
    return unique.size ? request(`ids=${[...unique]}`, signal) : [];
  }

  return { resolve, suggest };
}

export const entityCatalogs = {
  keyword: entityCatalog({
    path: "keywords",
    phases: ["prefix", "contains"],
    preferLater: true,
  }),
  person: entityCatalog({ path: "people", phases: ["local", "remote"] }),
  company: entityCatalog({ path: "companies", phases: ["local", "remote"] }),
};

export type EntityKind = keyof typeof entityCatalogs;
