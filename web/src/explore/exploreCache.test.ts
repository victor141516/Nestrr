import { describe, expect, it } from "vitest";
import { createResultCache, resultCacheKey } from "./exploreCache";
import { createMovieFilters } from "./movieFilters";

const result = (id: number) => ({
  items: [{ id }],
  page: 1,
  totalPages: 1,
  totalResults: 1,
});

describe("explore result cache", () => {
  it("forgets the least recently used search", () => {
    const cache = createResultCache(2);
    cache.set("a", result(1));
    cache.set("b", result(2));
    cache.get("a");
    cache.set("c", result(3));
    expect(cache.get("b")).toBeUndefined();
    expect(cache.get("a")).toEqual(result(1));
    expect(cache.get("c")).toEqual(result(3));
  });

  it("identifies a search by its filters, not by their names", () => {
    const state = (name: string, sort: "title" | "rating" = "title") => ({
      kind: "movie" as const,
      query: "",
      filters: { ...createMovieFilters(), cast: [{ id: 7, name }] },
      downloaded: false,
      sort,
    });
    const key = resultCacheKey(state("7"), "en-US");
    expect(resultCacheKey(state("Actor"), "en-US")).toBe(key);
    expect(resultCacheKey(state("7", "rating"), "en-US")).not.toBe(key);
    expect(resultCacheKey(state("7"), "es-ES")).not.toBe(key);
  });
});
