import { fireEvent, screen, waitFor } from "@testing-library/vue";
import { afterEach, describe, expect, it, vi } from "vitest";
import {
  availabilityStream,
  deferred,
  failure,
  fakeBackend,
  mountApp,
  playable,
  playerParams,
  resetApp,
  sendPlayerEvent,
  type BackendRequest,
} from "../testing/appHarness";

afterEach(resetApp);

const settled = () => new Promise((done) => setTimeout(done, 30));
const player = () =>
  document.querySelector<HTMLIFrameElement>("iframe.player-frame");

const catalog = {
  "GET /catalog/movie/1": { id: 1, title: "Alpha" },
  "GET /progress/movie/1": { positionSeconds: 0 },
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
  "POST /availability/check": ({ body }: BackendRequest) => ({
    items: body.items.map((input: any) => ({ ...input, ...playable(input) })),
  }),
  "GET /availability/stream": (request: BackendRequest) =>
    availabilityStream(request, playable),
  "POST /playback/grant": ({ body }: BackendRequest) => playable(body),
};
const savedMovie = {
  mediaType: "movie",
  tmdbId: 1,
  positionSeconds: 500,
  resumeSeconds: 495,
  durationSeconds: 1000,
  started: true,
  watched: false,
  updatedAt: "2026-08-31T10:00:00Z",
};

async function open(path: string, overrides = {}) {
  const backend = fakeBackend({ ...catalog, ...overrides });
  const mounted = await mountApp(path);
  await waitFor(() => expect(player()).toBeTruthy());
  return { backend, ...mounted };
}

describe("answers that arrive after the player moved on", () => {
  it("keeps the player closed when the next episode resolves too late", async () => {
    const navigation = deferred();
    const { backend } = await open("/tv/7?season=1&episode=1&play=1", {
      "POST /playback/navigation": () => navigation.promise,
    });
    sendPlayerEvent("next-requested");
    await waitFor(() =>
      expect(backend.sent("POST", "/playback/navigation")).toHaveLength(1),
    );
    sendPlayerEvent("closed");
    await waitFor(() => expect(player()).toBeNull());
    navigation.resolve({
      showId: 7,
      showName: "Saga",
      item: { id: 712, season_number: 1, episode_number: 2 },
      availability: playable({ kind: "episode", tmdbId: 712 }),
    });
    await settled();
    expect(player()).toBeNull();
    expect(backend.sent("POST", "/playback/grant")).toHaveLength(1);
  });

  it("explains a failed episode change and keeps the current player", async () => {
    await open("/tv/7?season=1&episode=1&play=1", {
      "POST /playback/navigation": () =>
        failure(502, "The adjacent episode could not be resolved."),
    });
    sendPlayerEvent("next-requested");
    // Queried by role: only what is actually displayed is accessible.
    expect((await screen.findByRole("status")).textContent).toContain(
      "The adjacent episode could not be resolved.",
    );
    expect(playerParams()!.get("contentId")).toBe("episode:711");
  });

  it("keeps the position saved by the closing event", async () => {
    await open("/movie/1?play=1", { "POST /playback/events": savedMovie });
    sendPlayerEvent("closed");
    await waitFor(() => expect(player()).toBeNull());
    await screen.findByRole("button", { name: "Resume" });
    expect(document.querySelector(".facts")!.textContent).toContain("8:20");
  });

  it("reloads the lists when an overtaken event marked the title watched", async () => {
    const ended = deferred();
    const { backend } = await open("/movie/1?play=1", {
      "POST /playback/events": ({ body }: BackendRequest) =>
        body.type === "ended" ? ended.promise : {},
    });
    const before = backend.sent("GET", "/lists").length;
    sendPlayerEvent("ended");
    sendPlayerEvent("closed");
    await waitFor(() => expect(player()).toBeNull());
    ended.resolve({ ...savedMovie, watched: true });
    await waitFor(() =>
      expect(backend.sent("GET", "/lists").length).toBe(before + 1),
    );
  });

  it("does not let an older answer replace newer progress", async () => {
    const early = deferred();
    await open("/movie/1?play=1", {
      "POST /playback/events": ({ body }: BackendRequest) =>
        body.type === "heartbeat" ? early.promise : savedMovie,
    });
    sendPlayerEvent("heartbeat");
    sendPlayerEvent("closed");
    await screen.findByRole("button", { name: "Resume" });
    early.resolve({
      ...savedMovie,
      positionSeconds: 60,
      updatedAt: "2026-08-31T09:00:00Z",
    });
    await settled();
    expect(document.querySelector(".facts")!.textContent).toContain("8:20");
  });

  it("reopens an expired watch party room once and never plays it solo", async () => {
    sessionStorage.setItem(
      "nestrr:watch-party:room-9",
      "https://plarr.example/#/play/film?room=room-9",
    );
    const { backend } = await open("/movie/1?play=1&room=room-9");
    const first = player();
    sendPlayerEvent("authorization-expired");
    await waitFor(() => expect(player()).not.toBe(first));
    expect(playerParams()!.get("room")).toBe("room-9");
    const second = player();

    sendPlayerEvent("authorization-expired");
    await screen.findByText("Playback authorization expired");
    expect(player()).toBe(second);
    expect(backend.sent("POST", "/playback/grant")).toHaveLength(0);
  });

  it("reports a refused grant once while availability keeps arriving", async () => {
    const backend = fakeBackend({
      ...catalog,
      "POST /playback/grant": () => failure(403, "Playback refused"),
    });
    await mountApp("/tv/7?season=1&episode=1&play=1");
    await screen.findByText("Playback refused");
    await settled();
    expect(backend.sent("POST", "/playback/grant")).toHaveLength(1);
    await fireEvent.scroll(window);
  });

  it("drops the autoplay countdown when another episode is opened", async () => {
    const watched = {
      ...savedMovie,
      mediaType: "episode",
      tmdbId: 711,
      showTmdbId: 7,
      watched: true,
    };
    const { backend } = await open("/tv/7?season=1&episode=1&play=1", {
      "POST /playback/events": ({ body }: BackendRequest) =>
        body.tmdbId === 711 ? watched : {},
      "POST /playback/navigation": ({ body }: BackendRequest) => ({
        showId: 7,
        showName: "Saga",
        item: {
          id: 711 + body.episode,
          season_number: 1,
          episode_number: body.episode + 1,
        },
        availability: { available: true },
      }),
    });
    vi.useFakeTimers({ toFake: ["setInterval", "clearInterval"] });
    sendPlayerEvent("ended");
    await vi.waitFor(() =>
      expect(document.querySelector(".autoplay")).toBeTruthy(),
    );
    sendPlayerEvent("next-requested");
    await vi.waitFor(() =>
      expect(playerParams()!.get("contentId")).toBe("episode:712"),
    );
    expect(document.querySelector(".autoplay")).toBeNull();
    vi.advanceTimersByTime(6_000);
    await settled();
    expect(backend.sent("POST", "/playback/navigation")).toHaveLength(1);
  });

  it("reloads the lists only when the title becomes watched", async () => {
    let watched = false;
    const { backend } = await open("/movie/1?play=1", {
      "POST /playback/events": () => ({ ...savedMovie, watched }),
    });
    const events = () => backend.sent("POST", "/playback/events").length;
    const before = backend.sent("GET", "/lists").length;
    const beat = async () => {
      const sent = events();
      sendPlayerEvent("heartbeat");
      await waitFor(() => expect(events()).toBe(sent + 1));
      await settled();
    };
    await beat();
    expect(backend.sent("GET", "/lists")).toHaveLength(before);
    watched = true;
    await beat();
    await beat();
    await beat();
    expect(backend.sent("GET", "/lists")).toHaveLength(before + 1);
  });
});
