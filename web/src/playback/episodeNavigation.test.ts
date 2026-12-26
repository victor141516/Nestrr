import { describe, expect, it } from "vitest";
import { episodeNavigationCapabilities } from "./episodeNavigation";

const seasons = [
  { season: { season_number: 0, episode_count: 3 }, episodes: [] },
  { season: { season_number: 1, episode_count: 2 }, episodes: [] },
  { season: { season_number: 2, episode_count: 3 }, episodes: [] },
];

describe("episodeNavigationCapabilities", () => {
  it("does not expose navigation before the first regular episode", () => {
    expect(
      episodeNavigationCapabilities(seasons, {
        season_number: 1,
        episode_number: 1,
      }),
    ).toEqual({ hasPrevious: false, hasNext: true });
  });

  it("uses adjacent seasons at season boundaries", () => {
    expect(
      episodeNavigationCapabilities(seasons, {
        season_number: 1,
        episode_number: 2,
      }),
    ).toEqual({ hasPrevious: true, hasNext: true });
    expect(
      episodeNavigationCapabilities(seasons, {
        season_number: 2,
        episode_number: 3,
      }),
    ).toEqual({ hasPrevious: true, hasNext: false });
  });

  it("prefers the loaded episode order when it is available", () => {
    expect(
      episodeNavigationCapabilities(
        [
          {
            season: { season_number: 1, episode_count: 5 },
            episodes: [{ episode_number: 2 }, { episode_number: 4 }],
          },
        ],
        { season_number: 1, episode_number: 4 },
      ),
    ).toEqual({ hasPrevious: true, hasNext: false });
  });
});
