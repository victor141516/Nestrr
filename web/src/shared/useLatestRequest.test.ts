import { effectScope } from "vue";
import { describe, expect, it } from "vitest";
import { useLatestRequest } from "./useLatestRequest";

describe("useLatestRequest", () => {
  it("accepts only the newest request and aborts the one it replaces", () => {
    const requests = effectScope().run(() => useLatestRequest())!;
    const first = requests.begin();
    const second = requests.begin();

    expect(first.isLatest()).toBe(false);
    expect(first.signal.aborted).toBe(true);
    expect(second.isLatest()).toBe(true);
    expect(second.signal.aborted).toBe(false);
  });

  it("abandons the pending request when its owner is disposed", () => {
    const scope = effectScope();
    const pending = scope.run(() => useLatestRequest())!.begin();

    scope.stop();

    expect(pending.isLatest()).toBe(false);
    expect(pending.signal.aborted).toBe(true);
  });
});
