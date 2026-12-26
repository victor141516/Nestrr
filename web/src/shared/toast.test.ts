import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createToast } from "./toast";

describe("toast", () => {
  beforeEach(() => void vi.useFakeTimers());
  afterEach(() => void vi.useRealTimers());

  it("shows each message for its full three seconds", () => {
    const toast = createToast();
    toast.flash("first");
    vi.advanceTimersByTime(2_500);
    toast.flash("second");
    vi.advanceTimersByTime(2_900);
    expect(toast.message.value).toBe("second");
    vi.advanceTimersByTime(100);
    expect(toast.message.value).toBe("");
  });

  it("shows why a guarded action failed", async () => {
    const toast = createToast();
    await toast.guard(async (name: string) => {
      throw new Error(`${name} is locked`);
    })("Database");
    expect(toast.message.value).toBe("Database is locked");
  });
});
