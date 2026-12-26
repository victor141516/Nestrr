import { fireEvent, screen, waitFor } from "@testing-library/vue";
import { afterEach, describe, expect, it, vi } from "vitest";
import {
  availabilityStream,
  deferred,
  fakeBackend,
  mountApp,
  playable,
  playerParams,
  resetApp,
  sendPlayerEvent,
  type BackendRequest,
} from "../testing/appHarness";

afterEach(resetApp);

const settled = () => new Promise((done) => setTimeout(done, 20));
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
  "POST /playback/grant": ({ body }: BackendRequest) => ({
    ...playable(body),
    playbackToken: "grant",
  }),
};

async function openMovie(overrides = {}) {
  const backend = fakeBackend({ ...catalog, ...overrides });
  const mounted = await mountApp("/movie/1");
  await fireEvent.click(await screen.findByRole("button", { name: "Play" }));
  await waitFor(() => expect(player()).toBeTruthy());
  return { backend, ...mounted };
}

async function openEpisode(overrides = {}) {
  const backend = fakeBackend({ ...catalog, ...overrides });
  const mounted = await mountApp("/tv/7?season=1&episode=1&play=1");
  await waitFor(() => expect(player()).toBeTruthy());
  return { backend, ...mounted };
}

describe("playback", () => {
  it("opens a granted player with its context and records it in the URL", async () => {
    const { router } = await openMovie();
    expect(Object.fromEntries(playerParams()!)).toMatchObject({
      contentId: "movie:1",
      title: "Alpha",
      audio: "en",
      parentOrigin: location.origin,
      playbackToken: "grant",
    });
    await waitFor(() => expect(router.currentRoute.value.query.play).toBe("1"));
  });

  it("does not open a title over the page that replaced it", async () => {
    const grant = deferred();
    const backend = fakeBackend({
      ...catalog,
      "GET /catalog/movie/2": { id: 2, title: "Beta" },
      "POST /playback/grant": () => grant.promise,
    });
    const { router } = await mountApp("/movie/1");
    await fireEvent.click(await screen.findByRole("button", { name: "Play" }));
    await waitFor(() =>
      expect(backend.sent("POST", "/playback/grant")).toHaveLength(1),
    );
    await router.push("/movie/2");
    await screen.findByRole("heading", { name: "Beta" });
    grant.resolve(playable({ kind: "movie", tmdbId: 1 }));
    await settled();
    expect(player()).toBeNull();
    expect(router.currentRoute.value.fullPath).toBe("/movie/2");
  });

  it("opens the episode another page links to", async () => {
    const backend = fakeBackend(catalog);
    const { router } = await mountApp("/movie/1");
    await screen.findByRole("heading", { name: "Alpha" });
    await router.push("/tv/7?season=1&episode=2&play=1");
    await waitFor(() =>
      expect(playerParams()?.get("contentId")).toBe("episode:712"),
    );
    expect(backend.sent("POST", "/playback/grant")).toHaveLength(1);
  });

  it("goes on with a show from the top of its page", async () => {
    fakeBackend({
      ...catalog,
      "GET /progress": {
        items: [
          {
            mediaType: "episode",
            tmdbId: 711,
            showTmdbId: 7,
            seasonNumber: 1,
            episodeNumber: 1,
            started: true,
            watched: true,
            updatedAt: "2026-08-31T00:00:00Z",
          },
        ],
      },
    });
    await mountApp("/tv/7");
    await fireEvent.click(
      await screen.findByRole("button", { name: "Play S01E02" }),
    );
    await waitFor(() =>
      expect(playerParams()?.get("contentId")).toBe("episode:712"),
    );
  });

  it("plays an episode from its row, then the next and the previous one", async () => {
    fakeBackend({
      ...catalog,
      "POST /playback/navigation": ({ body }: BackendRequest) => {
        const episode = body.direction === "next" ? 2 : 1;
        return {
          showId: 7,
          showName: "Saga",
          item: {
            id: 710 + episode,
            season_number: 1,
            episode_number: episode,
          },
          availability: { available: true },
        };
      },
    });
    const { router } = await mountApp("/tv/7?season=1");
    await fireEvent.click(
      await waitFor(() => {
        const row = document.querySelector("button.episode-visual");
        if (!row) throw new Error("no episode can be played yet");
        return row;
      }),
    );
    const plays = (id: number, episode: string) =>
      waitFor(() => {
        expect(playerParams()?.get("contentId")).toBe(`episode:${id}`);
        expect(router.currentRoute.value.query).toMatchObject({
          play: "1",
          episode,
        });
      });
    await plays(711, "1");
    sendPlayerEvent("next-requested");
    await plays(712, "2");
    sendPlayerEvent("previous-requested");
    await plays(711, "1");
  });

  it("restores a movie from the URL without pushing another entry", async () => {
    fakeBackend(catalog);
    const { router } = await mountApp("/movie/1?play=1");
    const push = vi.spyOn(router, "push");
    await waitFor(() => expect(player()).toBeTruthy());
    expect(push).not.toHaveBeenCalled();
  });

  it("restores an episode once its availability arrives", async () => {
    const { backend } = await openEpisode();
    expect(playerParams()!.get("contentId")).toBe("episode:711");
    expect(playerParams()!.get("title")).toBe("Saga");
    expect(playerParams()!.get("season")).toBe("1");
    expect(playerParams()!.get("episode")).toBe("1");
    expect(playerParams()!.get("hasPrevious")).toBe("0");
    expect(playerParams()!.get("hasNext")).toBe("1");
    expect(backend.sent("POST", "/playback/grant")).toHaveLength(1);
  });

  it("restores a watch party from the room kept by this tab", async () => {
    sessionStorage.setItem(
      "nestrr:watch-party:room-9",
      "https://plarr.example/#/play/film?room=room-9",
    );
    const backend = fakeBackend(catalog);
    await mountApp("/movie/1?play=1&room=room-9");
    await waitFor(() => expect(player()).toBeTruthy());
    expect(playerParams()!.get("room")).toBe("room-9");
    expect(backend.sent("POST", "/playback/grant")).toHaveLength(0);
  });

  it("closes playback when the watch party room is unknown to this tab", async () => {
    fakeBackend(catalog);
    const { router } = await mountApp("/movie/1?play=1&room=missing");
    await waitFor(() =>
      expect(router.currentRoute.value.query.play).toBeUndefined(),
    );
    expect(router.currentRoute.value.query.room).toBeUndefined();
    expect(player()).toBeNull();
  });

  it("creates a watch party and keeps its room in the URL", async () => {
    fakeBackend({
      ...catalog,
      "POST /playback/rooms": {
        roomId: "room-1",
        playerUrl: "https://plarr.example/#/play/film?room=room-1",
      },
    });
    const { router } = await mountApp("/movie/1");
    await fireEvent.click(
      await screen.findByRole("button", { name: "Watch party" }),
    );
    await waitFor(() =>
      expect(router.currentRoute.value.query).toMatchObject({
        play: "1",
        room: "room-1",
      }),
    );
    expect(sessionStorage.getItem("nestrr:watch-party:room-1")).toContain(
      "room=room-1",
    );
  });

  it("reports player events with the media identity and qualification", async () => {
    const now = vi.spyOn(performance, "now");
    const { backend } = await openEpisode();
    now.mockReturnValue(1_000);
    sendPlayerEvent("play");
    for (const at of [11_000, 21_000, 31_000]) {
      now.mockReturnValue(at);
      sendPlayerEvent("heartbeat");
    }
    await waitFor(() =>
      expect(backend.sent("POST", "/playback/events")).toHaveLength(4),
    );
    const bodies = backend
      .sent("POST", "/playback/events")
      .map((request) => request.body);
    expect(bodies[0]).toMatchObject({
      source: "plarr",
      type: "play",
      mediaType: "episode",
      tmdbId: 711,
      showTmdbId: 7,
      seasonNumber: 1,
      episodeNumber: 1,
    });
    expect(bodies.map((body) => body.qualified)).toEqual([
      false,
      false,
      false,
      true,
    ]);
  });

  it("renews an expired authorization once, at the reported position", async () => {
    const { backend } = await openMovie();
    sendPlayerEvent("authorization-expired", { positionSeconds: 321 });
    await waitFor(() => expect(playerParams()?.get("start")).toBe("321"));
    expect(backend.sent("POST", "/playback/grant")).toHaveLength(2);
    expect(backend.sent("POST", "/playback/events")).toHaveLength(0);

    sendPlayerEvent("authorization-expired");
    await screen.findByText("Playback authorization expired");
    expect(backend.sent("POST", "/playback/grant")).toHaveLength(2);
  });

  it("closes the player and its URL state when Plarr closes", async () => {
    const { backend, router } = await openMovie();
    await waitFor(() => expect(router.currentRoute.value.query.play).toBe("1"));
    sendPlayerEvent("closed");
    await waitFor(() => expect(player()).toBeNull());
    await waitFor(() =>
      expect(router.currentRoute.value.query.play).toBeUndefined(),
    );
    expect(backend.sent("POST", "/playback/events")).toHaveLength(1);
  });

  it("counts down to the next episode after a watched one ends", async () => {
    const { backend, router } = await openEpisode({
      "POST /playback/events": {
        mediaType: "episode",
        tmdbId: 711,
        showTmdbId: 7,
        started: true,
        watched: true,
        updatedAt: "2026-08-31T00:00:00Z",
      },
      "POST /playback/navigation": {
        showId: 7,
        showName: "Saga",
        item: { id: 712, season_number: 1, episode_number: 2, name: "Two" },
        availability: playable({ kind: "episode", tmdbId: 712 }),
      },
    });
    vi.useFakeTimers({ toFake: ["setInterval", "clearInterval"] });
    sendPlayerEvent("ended");
    await vi.waitFor(() =>
      expect(document.querySelector(".autoplay")).toBeTruthy(),
    );
    expect(backend.sent("POST", "/playback/navigation")).toHaveLength(0);
    vi.advanceTimersByTime(5_000);
    await vi.waitFor(() =>
      expect(playerParams()?.get("contentId")).toBe("episode:712"),
    );
    expect(backend.sent("POST", "/playback/navigation")[0]?.body).toMatchObject(
      { direction: "next", showId: 7, season: 1, episode: 1 },
    );
    await vi.waitFor(() =>
      expect(router.currentRoute.value.query.episode).toBe("2"),
    );
  });

  it("opens the show at the next episode when it is not downloaded", async () => {
    const { router } = await openEpisode({
      "POST /playback/navigation": {
        showId: 7,
        showName: "Saga",
        item: { id: 712, season_number: 1, episode_number: 2, name: "Two" },
        availability: { available: false },
      },
    });
    sendPlayerEvent("next-requested");
    await waitFor(() => expect(player()).toBeNull());
    await waitFor(() =>
      expect(router.currentRoute.value.fullPath).toBe(
        "/tv/7?season=1&episode=2",
      ),
    );
    await settled();
    expect(player()).toBeNull();
  });
});
