import { cleanup, render } from "@testing-library/vue";
import { defineComponent, nextTick, shallowRef } from "vue";
import { createMemoryHistory, createRouter } from "vue-router";
import { afterEach, describe, expect, it, vi } from "vitest";
import { useTelevisionNavigation } from "./useTelevisionNavigation";

const settled = () => new Promise((done) => setTimeout(done, 10));

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  window.history.replaceState(null, "", "/");
});

async function mountPage() {
  window.history.replaceState(null, "", "/?tv=1");
  const measured = vi
    .spyOn(HTMLElement.prototype, "getBoundingClientRect")
    .mockReturnValue(new DOMRect(0, 0, 10, 10));
  // jsdom has no layout, so it does not implement scrolling to an element.
  HTMLElement.prototype.scrollIntoView = () => {};
  const cards = shallowRef<number[]>([]);
  const notices = shallowRef(0);
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [{ path: "/", component: { render: () => null } }],
  });
  await router.push("/");
  render(
    defineComponent({
      setup() {
        useTelevisionNavigation({
          player: () => null,
          closePlayer: () => {},
          screen: () => 1,
          settling: () => false,
        });
        return { cards, notices };
      },
      template: `
        <a href="#/">Home</a>
        <details><summary>Menu</summary><button>Hidden</button></details>
        <aside><i v-for="n in notices" :key="n" /></aside>
        <main class="main-view">
          <a v-for="card in cards" :key="card" class="media-card"
            :href="'#/movie/' + card">{{ card }}</a>
        </main>`,
    }),
    { global: { plugins: [router] } },
  );
  await settled();
  return { cards, measured, notices };
}

describe("television focus", () => {
  it("moves to the first card once the page has any", async () => {
    const { cards } = await mountPage();
    expect(document.activeElement?.textContent).toBe("Home");
    cards.value = [1, 2];
    await settled();
    expect(document.activeElement?.textContent).toBe("1");
    cards.value = [2];
    await settled();
    expect(document.activeElement?.textContent).toBe("2");
  });

  it("measures only the focused element while it stays on screen", async () => {
    const { cards, measured, notices } = await mountPage();
    cards.value = Array.from({ length: 50 }, (_, index) => index);
    await settled();
    measured.mockClear();
    cards.value = [...cards.value, 50];
    await settled();
    expect(measured).toHaveBeenCalledTimes(1);

    measured.mockClear();
    notices.value = 3;
    await nextTick();
    await settled();
    expect(measured).not.toHaveBeenCalled();
  });

  it("does not go into a closed menu", async () => {
    const { measured } = await mountPage();
    // Chrome gives a position to what the menu hides.
    const top: Record<string, number> = { Home: 0, Hidden: 20, Menu: 40 };
    measured.mockImplementation(function (this: HTMLElement) {
      return new DOMRect(0, top[this.textContent ?? ""] ?? 0, 10, 10);
    });
    const down = () =>
      window.dispatchEvent(new KeyboardEvent("keydown", { key: "ArrowDown" }));
    down();
    expect(document.activeElement?.textContent).toBe("Menu");
    document.querySelector("details")!.open = true;
    document.querySelector("a")!.focus();
    down();
    expect(document.activeElement?.textContent).toBe("Hidden");
  });
});
