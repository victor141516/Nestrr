import { describe, expect, it } from "vitest";
import { episodeCode, formatSeconds } from "./format";

describe("formatters", () => {
  it("writes a position with hours only when there are any", () => {
    expect(formatSeconds(500.9)).toBe("8:20");
    expect(formatSeconds(3_725)).toBe("1:02:05");
    expect(formatSeconds(-1)).toBe("0:00");
  });

  it("codes regular episodes only", () => {
    expect(episodeCode({ season_number: 2, episode_number: 7 })).toBe("S02E07");
    expect(episodeCode({ season_number: 0, episode_number: 7 })).toBe("");
  });
});
