// @vitest-environment jsdom
import { fireEvent, render } from "@testing-library/vue";
import { describe, expect, it } from "vitest";
import ExploreToolbar from "./ExploreToolbar.vue";
import { createMovieFilters } from "./movieFilters";

const props = {
  query: "",
  sort: "popularity" as const,
  searchType: "movie" as const,
  downloadedOnly: false,
  busy: false,
  filterPanelOpen: false,
  movieFilterCount: 0,
  movieFilterDraft: createMovieFilters(),
  movieGenres: [],
  movieCountries: [],
  filterOptionsLoading: false,
  rottenTomatoesEnabled: false,
};

describe("ExploreToolbar", () => {
  it("uses a stable segmented track and emits media changes", async () => {
    const view = render(ExploreToolbar, {
      props,
      global: { stubs: { AppIcon: true } },
    });

    expect(view.container.querySelector(".media-type-selection")).toBeTruthy();
    await fireEvent.click(view.getByRole("button", { name: "Shows" }));
    expect(view.emitted().selectType).toEqual([["tv"]]);
  });

  it("emits the downloaded dataset selection", async () => {
    const view = render(ExploreToolbar, {
      props,
      global: { stubs: { AppIcon: true } },
    });

    await fireEvent.click(
      view.container.querySelector('input[type="checkbox"]')!,
    );
    expect(view.emitted().setDownloadedOnly).toEqual([[true]]);
  });

  it("uses the custom sort menu and emits its selection", async () => {
    const view = render(ExploreToolbar, {
      props,
      global: { stubs: { AppIcon: true } },
    });

    await fireEvent.click(view.container.querySelector(".app-select-trigger")!);
    await fireEvent.click(
      view.container.querySelector(
        '[role="menuitemradio"][data-value="release"]',
      )!,
    );

    expect(view.emitted().changeSort).toEqual([["release"]]);
    // It keeps naming the current sort until the search has changed.
    expect(
      view.container.querySelector(".app-select-trigger")?.textContent,
    ).toContain("Popularity");
  });

  it("keeps the search action label stable during background loading", () => {
    const view = render(ExploreToolbar, {
      props: { ...props, query: "Dune", busy: true },
      global: { stubs: { AppIcon: true } },
    });

    const search = view.container.querySelector(
      ".search-control .primary",
    ) as HTMLButtonElement;
    expect(search.textContent?.trim()).toBe("Search");
    expect((search as HTMLButtonElement).disabled).toBe(false);
  });

  it("settles the search when focus leaves the search control", async () => {
    const view = render(ExploreToolbar, {
      props: { ...props, query: "Dune" },
      global: { stubs: { AppIcon: true } },
    });
    const input = view.container.querySelector(
      ".search-control input",
    ) as HTMLInputElement;
    await fireEvent.focus(input);
    await fireEvent.focusOut(input, { relatedTarget: document.body });
    expect(view.emitted().settle).toHaveLength(1);
  });
});
