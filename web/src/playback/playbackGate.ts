import type { PlarrEvent } from "./playerProtocol";

const qualifyingMs = 30_000;
const longestIntervalMs = 10_000;
const stoppedEvents = ["pause", "closed", "page-hidden", "ended"];

/** Decides when a viewing is long enough to be recorded as progress. */
export type PlaybackGate = {
  sessionId: string;
  accumulatedMs: number;
  lastAt: number;
  playing: boolean;
  qualified: boolean;
  /** Titles started before are recorded from the first event. */
  hadProgress: boolean;
};

export function createGate(hadProgress: boolean): PlaybackGate {
  return {
    sessionId: "",
    accumulatedMs: 0,
    lastAt: 0,
    playing: false,
    qualified: hadProgress,
    hadProgress,
  };
}

export function advanceGate(
  gate: PlaybackGate,
  event: Pick<PlarrEvent, "type" | "sessionId" | "paused">,
  now: number,
): PlaybackGate {
  const next =
    gate.sessionId === event.sessionId
      ? { ...gate }
      : { ...createGate(gate.hadProgress), sessionId: event.sessionId };
  if (event.type === "seek") {
    next.accumulatedMs = 0;
    next.qualified = next.hadProgress;
  } else if (next.playing) {
    // Ignore long gaps caused by a sleeping/backgrounded tab. Heartbeats are
    // frequent, so a ten-second cap counts actual playback without allowing a
    // suspended page to satisfy the initial threshold.
    next.accumulatedMs += Math.min(longestIntervalMs, now - next.lastAt);
  }
  if (next.accumulatedMs >= qualifyingMs) next.qualified = true;
  next.playing =
    event.type === "play" ||
    (!event.paused && !stoppedEvents.includes(event.type));
  next.lastAt = now;
  return next;
}
