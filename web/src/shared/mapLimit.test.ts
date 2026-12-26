import { describe, expect, it } from "vitest";
import { mapLimit } from "./mapLimit";

describe("mapLimit", () => {
  it("keeps the order of the items within the concurrency limit", async () => {
    let active = 0;
    let peak = 0;
    const doubled = await mapLimit([3, 1, 2, 0], 2, async (value) => {
      peak = Math.max(peak, ++active);
      await new Promise((done) => setTimeout(done, value));
      active -= 1;
      return value * 2;
    });
    expect(doubled).toEqual([6, 2, 4, 0]);
    expect(peak).toBe(2);
  });

  it("starts nothing more once aborted", async () => {
    const controller = new AbortController();
    const started: number[] = [];
    const work = mapLimit(
      [1, 2, 3],
      1,
      async (value) => {
        started.push(value);
        controller.abort();
      },
      controller.signal,
    );
    await expect(work).rejects.toMatchObject({ name: "AbortError" });
    expect(started).toEqual([1]);
  });
});
