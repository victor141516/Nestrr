import { describe, expect, it } from "vitest";
import {
  playbackQuery,
  playbackRequested,
  withoutPlayback,
} from "./playbackRoute";

describe("playback navigation state", () => {
  it("adds a shareable movie playback flag without losing other query state", () => {
    const query = playbackQuery(
      { source: "library", room: "old" },
      { kind: "movie", item: { id: 1 } },
    );
    expect(query).toEqual({ source: "library", play: "1" });
    expect(playbackRequested(query)).toBe(true);
    expect(withoutPlayback({ ...query, room: "r" })).toEqual({
      source: "library",
    });
  });

  it("stores the selected season and episode for episode playback", () => {
    const item = {
      id: 1,
      season_number: 2,
      episode_number: 7,
      show: "Saga",
      showId: 9,
    };
    expect(playbackQuery({}, { kind: "episode", item })).toEqual({
      play: "1",
      season: "2",
      episode: "7",
    });
  });
});
