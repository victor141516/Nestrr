import { describe, expect, it } from "vitest";
import type { Episode } from "../media/types";
import type { Progress } from "../progress/progressStore";
import { nextEpisode } from "./nextEpisode";

const episode = (season_number: number, episode_number: number) =>
  ({
    id: season_number * 100 + episode_number,
    season_number,
    episode_number,
  }) as Episode;
const episodes = [
  episode(0, 1),
  episode(2, 1),
  episode(1, 1),
  episode(1, 2),
  episode(1, 3),
];

function next(
  progress: Record<number, Partial<Progress>>,
  downloaded: number[] = episodes.map(({ id }) => id),
  complete = true,
) {
  return nextEpisode(episodes, complete, {
    available: ({ id }) => downloaded.includes(id),
    progress: ({ id }) => progress[id] as Progress,
  });
}

describe("nextEpisode", () => {
  it("starts with the first regular episode", () => {
    expect(next({})?.id).toBe(101);
  });

  it("resumes the episode that was left most recently", () => {
    const halfway = (updatedAt: string) => ({ started: true, updatedAt });
    expect(
      next({
        101: halfway("2026-01-01T00:00:00Z"),
        103: halfway("2026-02-01T00:00:00Z"),
      })?.id,
    ).toBe(103);
  });

  it("follows the last watched episode, into the next season", () => {
    expect(next({ 101: { watched: true } })?.id).toBe(102);
    expect(next({ 103: { watched: true } })?.id).toBe(201);
  });

  it("only offers what is downloaded", () => {
    expect(next({ 101: { watched: true } }, [101, 103])?.id).toBe(103);
    expect(next({ 101: { started: true } }, [102])?.id).toBe(102);
    expect(next({}, [])).toBeNull();
    expect(next({}, [1])).toBeNull();
  });

  it("starts again when everything was watched", () => {
    const watched = { watched: true };
    expect(
      next({ 101: watched, 102: watched, 103: watched, 201: watched })?.id,
    ).toBe(101);
  });

  it("waits until every season is known, unless one is half way", () => {
    expect(next({}, [101], false)).toBeUndefined();
    expect(next({ 101: { started: true } }, [101], false)?.id).toBe(101);
  });
});
