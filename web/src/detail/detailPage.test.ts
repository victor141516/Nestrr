import { screen, waitFor, within } from "@testing-library/vue";
import { afterEach, describe, expect, it } from "vitest";
import {
  availabilityStream,
  deferred,
  failure,
  fakeBackend,
  mountApp,
  playable,
  resetApp,
  type BackendRequest,
} from "../testing/appHarness";

afterEach(resetApp);

const movies = {
  "GET /catalog/movie/1": { id: 1, title: "First" },
  "GET /catalog/movie/2": { id: 2, title: "Second" },
  "GET /progress/movie/1": { positionSeconds: 0 },
  "GET /progress/movie/2": { positionSeconds: 0 },
};
const show = {
  "GET /catalog/tv/7": {
    id: 7,
    name: "Saga",
    seasons: [
      { id: 71, season_number: 1, episode_count: 2, name: "Season 1" },
      { id: 72, season_number: 2, episode_count: 2, name: "Season 2" },
    ],
  },
  "GET /catalog/tv/7/season/1": {
    episodes: [
      { id: 711, season_number: 1, episode_number: 1, name: "One" },
      { id: 712, season_number: 1, episode_number: 2, name: "Two" },
    ],
  },
  "GET /catalog/tv/7/season/2": {
    episodes: [
      { id: 721, season_number: 2, episode_number: 1, name: "Three" },
      { id: 722, season_number: 2, episode_number: 2, name: "Four" },
    ],
  },
};

function season(view: { container: Element }, index: number) {
  return view.container.querySelectorAll<HTMLElement>(
    ".season-section details",
  )[index]!;
}

describe("detail page", () => {
  it("ignores a document that arrives after another title was opened", async () => {
    const first = deferred();
    const backend = fakeBackend({
      ...movies,
      "GET /catalog/movie/1": () => first.promise,
    });
    const { router } = await mountApp("/movie/2");
    await screen.findByRole("heading", { name: "Second" });
    await router.push("/movie/1");
    await waitFor(() =>
      expect(backend.sent("GET", "/catalog/movie/1")).toHaveLength(1),
    );
    await router.push("/movie/2");
    await screen.findByRole("heading", { name: "Second" });
    first.resolve({ id: 1, title: "First" });
    await new Promise((done) => setTimeout(done, 20));
    expect(screen.queryByRole("heading", { name: "First" })).toBeNull();
    expect(screen.getByRole("heading", { name: "Second" })).toBeTruthy();
  });

  it("renders without waiting for credits, keywords or recommendations", async () => {
    const recommendations = deferred();
    fakeBackend({
      ...movies,
      "GET /catalog/movie/1/credits": () => failure(500, "Credits are down"),
      "GET /catalog/movie/1/keywords": {
        keywords: [
          { id: 5, name: "heist" },
          { id: 5, name: "heist" },
        ],
      },
      "GET /catalog/movie/1/recommendations": () => recommendations.promise,
    });
    await mountApp("/movie/1");
    await screen.findByRole("heading", { name: "First" });
    expect(await screen.findAllByText("heist")).toHaveLength(1);
    expect(screen.queryByText("You may also like")).toBeNull();

    recommendations.resolve({
      results: Array.from({ length: 15 }, (_, index) => ({
        id: 100 + index,
        title: `Related ${index}`,
      })),
    });
    const heading = await screen.findByText("You may also like");
    expect(heading.parentElement!.querySelectorAll(".media-card")).toHaveLength(
      12,
    );
  });

  it("opens the season named by the route and summarises every season", async () => {
    const stream = deferred<void>();
    fakeBackend({
      ...show,
      "GET /availability/stream": async (request: BackendRequest) => {
        await stream.promise;
        return availabilityStream(request, (input) =>
          [711, 721, 722].includes(input.tmdbId) ? playable(input) : {},
        );
      },
    });
    const { view } = await mountApp("/tv/7?season=2");
    await screen.findByText("Episode 1 · Three");
    expect((season(view, 0) as HTMLDetailsElement).open).toBe(false);
    expect((season(view, 1) as HTMLDetailsElement).open).toBe(true);
    await waitFor(() =>
      expect(season(view, 0).querySelector(".state-pill")?.classList).toContain(
        "checking",
      ),
    );

    stream.resolve();
    await waitFor(() =>
      expect(
        season(view, 0).querySelector(".state-pill")?.textContent,
      ).toContain("1/2 Available"),
    );
    expect(season(view, 1).querySelector(".state-pill")?.classList).toContain(
      "complete",
    );
  });

  it("opens the season that is in progress when the route names none", async () => {
    fakeBackend({
      ...show,
      "GET /progress": {
        items: [
          {
            mediaType: "episode",
            tmdbId: 711,
            showTmdbId: 7,
            seasonNumber: 1,
            episodeNumber: 1,
            positionSeconds: 90,
            durationSeconds: 100,
            started: true,
            watched: false,
            updatedAt: "2026-08-31T00:00:00Z",
          },
        ],
      },
    });
    const { view } = await mountApp("/tv/7");
    await screen.findByText("Episode 1 · One");
    expect((season(view, 0) as HTMLDetailsElement).open).toBe(true);
    expect((season(view, 1) as HTMLDetailsElement).open).toBe(false);
    expect(within(season(view, 0)).getByText("90%")).toBeTruthy();
  });

  it("offers a retry when a season cannot be loaded", async () => {
    const backend = fakeBackend({
      ...show,
      "GET /catalog/tv/7/season/1": () => failure(502, "TMDB is down"),
    });
    await mountApp("/tv/7?season=1");
    const alert = await screen.findByRole("alert");
    expect(alert.textContent).toContain("TMDB is down");
    backend.handlers["GET /catalog/tv/7/season/1"] =
      show["GET /catalog/tv/7/season/1"];
    within(alert).getByRole("button", { name: "Retry" }).click();
    await screen.findByText("Episode 1 · One");
  });

  it("does not reload the title when only the episode selection changes", async () => {
    const backend = fakeBackend(show);
    const { router } = await mountApp("/tv/7");
    await screen.findByRole("heading", { name: "Saga" });
    await router.push("/tv/7?season=2&episode=1");
    await new Promise((done) => setTimeout(done, 20));
    expect(backend.sent("GET", "/catalog/tv/7")).toHaveLength(1);
  });
});
