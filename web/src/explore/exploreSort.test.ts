import { describe, expect, it } from "vitest";
import { discoverSortBy, sortMedia } from "./exploreSort";

const ids = (items: { id: number }[]) => items.map((item) => item.id);

describe("explore sorting", () => {
  it("uses the sort keys of each media type", () => {
    expect(discoverSortBy("title", "movie")).toBe("original_title.asc");
    expect(discoverSortBy("title", "tv")).toBe("original_name.asc");
    expect(discoverSortBy("release", "movie")).toBe(
      "primary_release_date.desc",
    );
    expect(discoverSortBy("release", "tv")).toBe("first_air_date.desc");
  });

  it("sorts titles upwards and everything else downwards, in a copy", () => {
    const original = [
      { id: 1, title: "Zulu", popularity: 4, release_date: "2001-01-01" },
      { id: 2, name: "alpha", popularity: 9, first_air_date: "1999-01-01" },
      { id: 3, title: "Mike" },
    ];
    expect(ids(sortMedia(original, "title"))).toEqual([2, 3, 1]);
    expect(ids(sortMedia(original, "popularity"))).toEqual([2, 1, 3]);
    expect(ids(sortMedia(original, "release"))).toEqual([1, 2, 3]);
    expect(ids(original)).toEqual([1, 2, 3]);
  });

  it("ranks thinly voted titles last only when asked to", () => {
    const items = [
      { id: 1, vote_average: 9.9, vote_count: 3 },
      { id: 2, vote_average: 0, vote_count: 500 },
      { id: 3, vote_average: 7, vote_count: 100 },
    ];
    expect(ids(sortMedia(items, "rating"))).toEqual([1, 3, 2]);
    expect(ids(sortMedia(items, "rating", 100))).toEqual([3, 2, 1]);
  });
});
