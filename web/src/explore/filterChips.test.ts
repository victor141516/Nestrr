import { describe, expect, it } from "vitest";
import { filterChips, withoutFilterGroup } from "./filterChips";
import { activeMovieFilterCount, createMovieFilters } from "./movieFilters";

const filters = {
  ...createMovieFilters(),
  yearMin: 1990,
  ratingMax: 9,
  rottenTomatoesMin: 80,
  runtimeMin: 90,
  ageMax: 13,
  includeGenres: [12],
  excludeGenres: [27],
  includeKeywords: [{ id: 1, name: "heist" }],
  excludeKeywords: [{ id: 2, name: "gore" }],
  includeCompanies: [{ id: 3, name: "Studio" }],
  productionCountries: ["US"],
  cast: [
    { id: 4, name: "Ada" },
    { id: 5, name: "Bo" },
  ],
  directors: [{ id: 6, name: "Cy" }],
};
const context = {
  kind: "movie" as const,
  rottenTomatoesEnabled: true,
  genreName: (id: number) => `genre ${id}`,
  countryName: (code: string) => `country ${code}`,
};

describe("filter chips", () => {
  it("describes every active filter", () => {
    expect(filterChips(filters, context).map((chip) => chip.label)).toEqual([
      `Release year: 1990–${new Date().getFullYear() + 5}`,
      "TMDB: 0–9",
      "Rotten Tomatoes: 80–100%",
      "Runtime: 90–600 min",
      "Age rating: 0–13",
      "+ genre 12",
      "− genre 27",
      "+ heist",
      "− gore",
      "Production companies: Studio",
      "Production countries: country US",
      "Cast: Ada, Bo",
      "Directors: Cy",
    ]);
    expect(filterChips(null, context)).toEqual([]);
  });

  it("leaves out filters that do not apply", () => {
    const groups = filterChips(filters, {
      ...context,
      kind: "tv",
      rottenTomatoesEnabled: false,
    }).map((chip) => chip.group);
    expect(groups).not.toContain("runtime");
    expect(groups).not.toContain("rottenTomatoes");
  });

  it("removes exactly the filter behind each chip", () => {
    let remaining = filters as ReturnType<typeof createMovieFilters>;
    for (const { group } of filterChips(filters, context)) {
      const before = activeMovieFilterCount(remaining);
      remaining = withoutFilterGroup(remaining, group);
      expect(activeMovieFilterCount(remaining)).toBe(before - 1);
    }
    expect(remaining).toEqual(createMovieFilters());
    expect(filters.includeGenres).toEqual([12]);
  });
});
