import { describe, expect, it } from "vitest";
import { episodeCode, formatDay, formatSeconds } from "./format";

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

  it("writes a day without moving it to another time zone", () => {
    expect(formatDay("2024-03-21", "en-US")).toBe("Mar 21, 2024");
    expect(formatDay(null)).toBe("");
    expect(formatDay("")).toBe("");
  });
});
