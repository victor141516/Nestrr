import { fireEvent, screen, waitFor } from "@testing-library/vue";
import { afterEach, describe, expect, it, vi } from "vitest";
import {
  failure,
  fakeBackend,
  mountApp,
  resetApp,
  type BackendRequest,
} from "../testing/appHarness";

afterEach(resetApp);

const settled = () => new Promise((done) => setTimeout(done, 40));
const movies = (page: number, pages = 3) => ({
  page,
  total_pages: pages,
  total_results: pages * 2,
  results: [1, 2].map((offset) => ({
    id: page * 10 + offset,
    title: `Film ${page}-${offset}`,
  })),
});
const paged = {
  "GET /catalog/discover/movie": ({ params }: BackendRequest) =>
    movies(Number(params.get("page"))),
};
const titles = () =>
  [...document.querySelectorAll(".media-card > b")].map(
    (element) => element.textContent,
  );
const loadMore = () => screen.findByRole("button", { name: "Load more" });

describe("explore page", () => {
  it("searches again without reloading lists, progress or integrations", async () => {
    const backend = fakeBackend(paged);
    const { router } = await mountApp("/");
    await screen.findByText("Film 1-1");
    await router.push("/?type=Movies&sort=release");
    await waitFor(() =>
      expect(
        backend
          .sent("GET", "/catalog/discover/movie")
          .at(-1)
          ?.params.get("sort_by"),
      ).toBe("primary_release_date.desc"),
    );
    await settled();
    for (const path of ["/lists", "/progress", "/integrations/status"])
      expect(backend.sent("GET", path)).toHaveLength(1);
  });

  it.each([
    ["a list", "/"],
    ["a text search", "/?type=Movies&q=film"],
  ])("keeps every loaded page of %s when coming back", async (_, path) => {
    fakeBackend({
      ...paged,
      "GET /catalog/search/movie": paged["GET /catalog/discover/movie"],
      "GET /catalog/movie/11": { id: 11, title: "Film 1-1" },
    });
    const { router } = await mountApp(path);
    await fireEvent.click(await loadMore());
    await screen.findByText("Film 2-2");
    const loaded = titles();
    expect(loaded).toHaveLength(4);
    await router.push("/movie/11");
    await screen.findByRole("heading", { name: "Film 1-1" });
    await router.push(path);
    await waitFor(() => expect(titles()).toEqual(loaded));
    await settled();
    expect(titles()).toEqual(loaded);
    await fireEvent.click(await loadMore());
    await screen.findByText("Film 3-1");
  });

  it("clears the error once a retry succeeds", async () => {
    const backend = fakeBackend({
      "GET /catalog/discover/movie": () => failure(502, "TMDB is down"),
    });
    await mountApp("/?type=Movies");
    const alert = await screen.findByRole("alert");
    expect(alert.textContent).toContain("TMDB is down");
    backend.handlers["GET /catalog/discover/movie"] = movies(1);
    await fireEvent.click(screen.getByRole("button", { name: "Retry" }));
    await screen.findByText("Film 1-1");
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("stops loading on scroll after a failure until the user retries", async () => {
    vi.spyOn(document.documentElement, "scrollHeight", "get").mockReturnValue(
      800,
    );
    const backend = fakeBackend({
      "GET /catalog/discover/movie": ({ params }: BackendRequest) =>
        params.get("page") === "1" ? movies(1) : failure(502, "TMDB is down"),
    });
    await mountApp("/");
    await loadMore();
    await fireEvent.scroll(window);
    expect((await screen.findByRole("alert")).textContent).toContain(
      "TMDB is down",
    );
    const attempts = backend.sent("GET", "/catalog/discover/movie").length;
    await fireEvent.scroll(window);
    await fireEvent.scroll(window);
    await settled();
    expect(backend.sent("GET", "/catalog/discover/movie")).toHaveLength(
      attempts,
    );
    backend.handlers["GET /catalog/discover/movie"] =
      paged["GET /catalog/discover/movie"];
    await fireEvent.click(await loadMore());
    await screen.findByText("Film 2-1");
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("sorts filtered shows by the show title key", async () => {
    const backend = fakeBackend({
      "GET /catalog/genre/tv/list": { genres: [] },
      "GET /catalog/configuration/countries": [
        { iso_3166_1: "US", english_name: "United States" },
      ],
    });
    await mountApp("/?type=Shows&sort=title&yearMin=2000");
    await screen.findByText("Saga");
    expect(
      backend.sent("GET", "/catalog/discover/tv")[0]?.params.get("sort_by"),
    ).toBe("original_name.asc");
  });

  it("bounds the per-title requests of a downloaded filter", async () => {
    let active = 0;
    let peak = 0;
    const count = 30;
    const details = Object.fromEntries(
      Array.from({ length: count }, (_, index) => [
        `GET /catalog/movie/${index + 1}`,
        async () => {
          peak = Math.max(peak, ++active);
          await new Promise((done) => setTimeout(done, 2));
          active -= 1;
          return { id: index + 1, runtime: 100 };
        },
      ]),
    );
    fakeBackend({
      ...details,
      "GET /library": {
        items: Array.from({ length: count }, (_, index) => ({
          tmdbId: index + 1,
          mediaType: "movie",
          metadata: { id: index + 1, title: `Local ${index + 1}` },
        })),
      },
      "GET /catalog/genre/movie/list": { genres: [] },
      "GET /catalog/configuration/countries": [],
    });
    await mountApp("/?downloaded=1&runtimeMin=90");
    await waitFor(() => expect(titles()).toHaveLength(count));
    expect(peak).toBeLessThanOrEqual(6);
  });

  it("offers the genres of the type that is selected in the open panel", async () => {
    fakeBackend({
      ...paged,
      "GET /catalog/genre/movie/list": {
        genres: [{ id: 12, name: "Adventure" }],
      },
      "GET /catalog/genre/tv/list": { genres: [{ id: 10766, name: "Soap" }] },
      "GET /catalog/configuration/countries": [],
    });
    await mountApp("/");
    await screen.findByText("Film 1-1");
    await fireEvent.click(screen.getByRole("button", { name: "Filters" }));
    await screen.findByRole("button", { name: "Neutral: Adventure" });
    await fireEvent.click(screen.getByRole("button", { name: "Shows" }));
    await screen.findByRole("button", { name: "Neutral: Soap" });
    expect(
      screen.queryByRole("button", { name: "Neutral: Adventure" }),
    ).toBeNull();
  });

  it("forgets a search that was being typed when the page is left", async () => {
    fakeBackend(paged);
    const { router } = await mountApp("/");
    await screen.findByText("Film 1-1");
    vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] });
    await fireEvent.update(
      screen.getByPlaceholderText("Movie or series title"),
      "dune",
    );
    await router.push("/settings");
    await vi.advanceTimersByTimeAsync(3_000);
    expect(router.currentRoute.value.fullPath).toBe("/settings");
  });
});
