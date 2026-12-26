import { fireEvent, screen, waitFor } from "@testing-library/vue";
import { afterEach, describe, expect, it, vi } from "vitest";
import {
  availabilityStream,
  failure,
  fakeBackend,
  mountApp,
  playable,
  resetApp,
  type BackendRequest,
} from "../testing/appHarness";

afterEach(resetApp);

const show = {
  "GET /catalog/tv/7": {
    id: 7,
    name: "Saga",
    seasons: [{ id: 71, season_number: 1, episode_count: 2, name: "Season 1" }],
  },
  "GET /catalog/tv/7/season/1": {
    episodes: [
      { id: 711, season_number: 1, episode_number: 1, name: "One" },
      { id: 712, season_number: 1, episode_number: 2, name: "Two" },
    ],
  },
};
const torrent = {
  infoHash: "a",
  name: "a",
  state: "downloading",
  progress: 0.1,
};
const settled = () => new Promise((done) => setTimeout(done, 30));

describe("detail actions", () => {
  it("marks an episode as watched and reports it", async () => {
    const backend = fakeBackend({
      ...show,
      "POST /progress/episode/711/watched": () => {
        const saved = {
          mediaType: "episode",
          tmdbId: 711,
          showTmdbId: 7,
          started: true,
          watched: true,
          updatedAt: "2026-08-31T00:00:00Z",
        };
        backend.handlers["GET /progress"] = { items: [saved] };
        return saved;
      },
    });
    await mountApp("/tv/7?season=1");
    await screen.findByText("Episode 1 · One");
    await fireEvent.click(
      screen.getAllByRole("button", { name: "Mark as watched" })[0]!,
    );
    await screen.findByText("Marked as watched");
    expect(
      screen.getAllByRole("button", { name: "Mark as unwatched" }),
    ).toHaveLength(1);
    expect(
      backend.sent("POST", "/progress/episode/711/watched")[0]?.body,
    ).toEqual({
      watched: true,
      showTmdbId: 7,
      seasonNumber: 1,
      episodeNumber: 1,
    });
  });

  it("does not claim a season was watched when its episodes are unknown", async () => {
    const backend = fakeBackend({
      ...show,
      "GET /catalog/tv/7/season/1": () => failure(502, "TMDB is down"),
      "POST /progress/episodes/watched": { items: [] },
    });
    await mountApp("/tv/7?season=1");
    await screen.findByText("TMDB is down");
    await fireEvent.click(
      screen.getByRole("button", { name: "Mark season as watched" }),
    );
    await settled();
    expect(backend.sent("POST", "/progress/episodes/watched")).toHaveLength(0);
    expect(screen.queryByText("Season marked as watched")).toBeNull();
  });

  it("reports a failed list change", async () => {
    fakeBackend({
      "GET /catalog/movie/1": { id: 1, title: "Alpha" },
      "GET /progress/movie/1": {},
      "GET /lists": {
        lists: [{ id: 1, systemKey: "favorites", name: "f", itemCount: 0 }],
      },
      "POST /lists/1/items": () => failure(500, "Storage is full"),
    });
    const { errors } = await mountApp("/movie/1");
    await fireEvent.click(
      await screen.findByRole("button", { name: "Favorites" }),
    );
    await screen.findByText("Storage is full");
    expect(errors).toHaveBeenCalledTimes(1);
  });

  it("reports a failed metadata refresh", async () => {
    const backend = fakeBackend({
      "GET /catalog/movie/1": { id: 1, title: "Alpha" },
      "GET /progress/movie/1": {},
    });
    await mountApp("/movie/1");
    const refresh = await screen.findByRole("button", {
      name: "Refresh metadata",
    });
    backend.handlers["GET /catalog/movie/1"] = () =>
      failure(502, "TMDB is down");
    await fireEvent.click(refresh);
    await screen.findByText("TMDB is down");
    expect(screen.getByRole("heading", { name: "Alpha" })).toBeTruthy();
  });

  it("polls every download in one request, and not while hidden", async () => {
    const backend = fakeBackend({
      ...show,
      "GET /availability/stream": (request: BackendRequest) =>
        availabilityStream(request, () => ({ torrent })),
    });
    const { view } = await mountApp("/tv/7?season=1");
    await waitFor(() =>
      expect(
        view.container.querySelectorAll("[role=progressbar]"),
      ).toHaveLength(2),
    );
    const before = backend.sent("POST", "/availability/check").length;
    const hidden = vi.spyOn(document, "hidden", "get").mockReturnValue(true);
    await new Promise((done) => setTimeout(done, 3_100));
    expect(backend.sent("POST", "/availability/check")).toHaveLength(before);
    hidden.mockReturnValue(false);
    backend.handlers["POST /availability/check"] = ({
      body,
    }: BackendRequest) => ({
      items: body.items.map((input: any) => ({
        ...input,
        torrent: { ...torrent, progress: 0.6 },
      })),
    });
    await waitFor(() => expect(screen.getAllByText("60%")).toHaveLength(2), {
      timeout: 4_000,
    });
    const polls = backend.sent("POST", "/availability/check").slice(before);
    expect(polls).toHaveLength(1);
    expect(polls[0]!.body.items.map((item: any) => item.tmdbId)).toEqual([
      711, 712,
    ]);
  }, 12_000);

  it("describes a downloaded show the same way on its page and on its card", async () => {
    fakeBackend({
      ...show,
      "POST /availability/check": ({ body }: BackendRequest) => ({
        items: body.items.map((input: any) => ({
          ...input,
          ...playable(input),
        })),
      }),
      "GET /catalog/tv/7/recommendations": { results: [] },
      "GET /availability/stream": (request: BackendRequest) =>
        request.params.get("items")
          ? availabilityStream(request, playable)
          : undefined,
    });
    const { router, view } = await mountApp("/?type=Shows");
    const indicator = () =>
      view.container.querySelector(".media-card .card-status-indicator")!;
    await waitFor(() =>
      expect(indicator().getAttribute("title")).toBe("Partially available"),
    );
    await router.push("/tv/7");
    await waitFor(() =>
      expect(view.container.querySelector(".facts")?.textContent).toContain(
        "Downloaded",
      ),
    );
    const seen: (string | null)[] = [];
    await router.push("/?type=Shows");
    await waitFor(() => expect(indicator()).toBeTruthy());
    seen.push(indicator().getAttribute("title"));
    expect(seen).toEqual(["Partially available"]);
  });

  it("reads progress once per page load", async () => {
    const backend = fakeBackend({
      "GET /catalog/movie/1": { id: 1, title: "Alpha" },
    });
    await mountApp("/movie/1");
    await screen.findByRole("heading", { name: "Alpha" });
    expect(
      backend.requests.filter(({ path }) => path.startsWith("/progress")),
    ).toHaveLength(1);
  });

  it("closes a menu on Escape and on a press outside of it", async () => {
    fakeBackend({
      "GET /catalog/movie/1": { id: 1, title: "Alpha" },
      "GET /progress/movie/1": {},
    });
    const { view } = await mountApp("/movie/1");
    await screen.findByRole("heading", { name: "Alpha" });
    const menu =
      view.container.querySelector<HTMLDetailsElement>(".custom-list-menu")!;
    const open = async () => {
      const toggled = new Promise((done) =>
        menu.addEventListener("toggle", done, { once: true }),
      );
      menu.open = true;
      await toggled;
    };
    await open();
    await fireEvent.pointerDown(menu.querySelector("button")!);
    expect(menu.open).toBe(true);
    await fireEvent.pointerDown(document.body);
    expect(menu.open).toBe(false);
    await open();
    await fireEvent.keyDown(document.body, { key: "Escape" });
    expect(menu.open).toBe(false);
    expect(document.activeElement).toBe(menu.querySelector("summary"));
  });
});
