import { describe, expect, it } from "vitest";
import { advanceGate, createGate, type PlaybackGate } from "./playbackGate";
import type { PlarrEventType } from "./playerProtocol";

/** Feeds [type, seconds, sessionId?] steps to a gate. */
function run(
  gate: PlaybackGate,
  ...steps: [PlarrEventType, number, string?][]
) {
  return steps.reduce(
    (current, [type, seconds, sessionId = "a"]) =>
      advanceGate(
        current,
        { type, sessionId, paused: type === "pause" },
        1_000 * seconds,
      ),
    gate,
  );
}
const beats = (from: number, to: number): [PlarrEventType, number][] =>
  Array.from({ length: (to - from) / 10 }, (_, index) => [
    "heartbeat",
    from + 10 * (index + 1),
  ]);

describe("playback gate", () => {
  it("qualifies after thirty seconds of playback", () => {
    expect(run(createGate(false), ["play", 0], ...beats(0, 20))).toMatchObject({
      accumulatedMs: 20_000,
      qualified: false,
    });
    expect(run(createGate(false), ["play", 0], ...beats(0, 30)).qualified).toBe(
      true,
    );
  });

  it("does not count paused time", () => {
    const gate = run(
      createGate(false),
      ["play", 0],
      ["pause", 5],
      ["heartbeat", 5],
      ["pause", 6],
      ["pause", 50],
    );
    expect(gate.accumulatedMs).toBe(6_000);
  });

  it("counts at most ten seconds between two events", () => {
    const gate = run(createGate(false), ["play", 0], ["heartbeat", 3_600]);
    expect(gate).toMatchObject({ accumulatedMs: 10_000, qualified: false });
  });

  it("starts again after a seek and in a new session", () => {
    const watched = run(createGate(false), ["play", 0], ...beats(0, 30));
    expect(run(watched, ["seek", 31])).toMatchObject({
      accumulatedMs: 0,
      qualified: false,
    });
    expect(run(watched, ["heartbeat", 31, "b"])).toMatchObject({
      accumulatedMs: 0,
      qualified: false,
    });
  });

  it("qualifies a title with earlier progress throughout", () => {
    const gate = createGate(true);
    expect(run(gate, ["opened", 0]).qualified).toBe(true);
    expect(run(gate, ["play", 0], ["seek", 1]).qualified).toBe(true);
    expect(run(gate, ["play", 0], ["play", 1, "b"]).qualified).toBe(true);
  });
});
