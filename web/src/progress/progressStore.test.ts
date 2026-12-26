import { afterEach, describe, expect, it, vi } from "vitest";
import {
  createProgressStore,
  progressPercent,
  type Progress,
} from "./progressStore";

const row = (fields: Partial<Progress>): Progress => ({
  mediaType: "movie",
  tmdbId: 1,
  positionSeconds: 10,
  durationSeconds: 100,
  resumeSeconds: 5,
  started: true,
  watched: false,
  updatedAt: "2026-08-31T10:00:00Z",
  ...fields,
});

afterEach(() => vi.unstubAllGlobals());

describe("progress store", () => {
  it("finds a title and whether it was left half way", () => {
    const store = createProgressStore();
    store.upsert(row({}));
    store.upsert(row({ tmdbId: 2, watched: true }));
    store.upsert(row({ mediaType: "episode", tmdbId: 1, showTmdbId: 7 }));
    expect(store.progressFor("movie", 1)?.showTmdbId).toBeUndefined();
    expect(store.progressFor("episode", 1)?.showTmdbId).toBe(7);
    expect(store.startedFor("movie", 1)).toBe(true);
    expect(store.startedFor("movie", 2)).toBe(false);
    expect(store.startedFor("tv", 7)).toBe(true);
    expect(store.startedFor("tv", 1)).toBe(false);
  });

  it("keeps the newest row of a title", () => {
    const store = createProgressStore();
    store.upsert(row({ positionSeconds: 50 }));
    store.upsert(
      row({ positionSeconds: 20, updatedAt: "2026-08-31T09:59:59.5Z" }),
    );
    expect(store.progressFor("movie", 1)?.positionSeconds).toBe(50);
    store.upsert(
      row({ positionSeconds: 60, updatedAt: "2026-08-31T10:00:00.25Z" }),
    );
    expect(store.items.value.map((item) => item.positionSeconds)).toEqual([60]);
  });

  it("holds only titles that were played", () => {
    const store = createProgressStore();
    store.upsert(row({ started: false }));
    expect(store.items.value).toEqual([]);
    store.upsert(row({}));
    store.upsert(row({ started: false, updatedAt: "2026-08-31T11:00:00Z" }));
    expect(store.items.value).toEqual([]);
  });

  it("measures how much of a title was seen", () => {
    expect(progressPercent()).toBe(0);
    expect(progressPercent(row({}))).toBe(10);
    expect(progressPercent(row({ positionSeconds: 500 }))).toBe(100);
    expect(progressPercent(row({ durationSeconds: 0 }))).toBe(0);
    expect(progressPercent(row({ watched: true, durationSeconds: 0 }))).toBe(
      100,
    );
  });
});
