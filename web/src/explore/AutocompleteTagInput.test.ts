import { fireEvent, render } from "@testing-library/vue";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { api } from "../shared/api/http";
import EntityTagInput from "./EntityTagInput.vue";

vi.mock("../shared/api/http", () => ({ api: vi.fn() }));

describe("entity suggestions", () => {
  beforeEach(() => void vi.useFakeTimers());
  afterEach(() => void vi.useRealTimers());

  it("waits for a pause in typing before searching both phases", async () => {
    vi.mocked(api).mockResolvedValue({
      results: [{ id: 9715, name: "superhero" }],
    });
    const view = render(EntityTagInput, {
      props: {
        id: "keywords",
        kind: "keyword",
        label: "Keywords",
        modelValue: [],
        placeholder: "Search keywords",
      },
    });
    const editor = view.container.querySelector<HTMLElement>(".tagify__input")!;
    await fireEvent.focus(editor);
    editor.textContent = "super";
    await fireEvent.input(editor);

    expect(api).not.toHaveBeenCalled();
    await vi.advanceTimersByTimeAsync(180);
    expect(vi.mocked(api).mock.calls.map(([path]) => path)).toEqual([
      "/keywords/search?q=super&phase=prefix&limit=12",
      "/keywords/search?q=super&phase=contains&limit=12",
    ]);
  });
});
