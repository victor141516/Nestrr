import { screen, waitFor } from "@testing-library/vue";
import { afterEach, describe, expect, it } from "vitest";
import {
  deferred,
  fakeBackend,
  mountApp,
  resetApp,
} from "../testing/appHarness";

afterEach(resetApp);

const movie = (id: number, title: string) => ({
  [`GET /catalog/movie/${id}`]: { id, title, release_date: "2026-01-01" },
  [`GET /catalog/movie/${id}/keywords`]: { keywords: [] },
  [`GET /catalog/movie/${id}/credits`]: {},
  [`GET /catalog/movie/${id}/recommendations`]: { results: [] },
  [`GET /progress/movie/${id}`]: {
    mediaType: "movie",
    tmdbId: id,
    positionSeconds: 0,
  },
});

describe("route loading", () => {
  it("keeps the boot screen until the first route load settles", async () => {
    const lists = deferred();
    const backend = fakeBackend({ "GET /lists": () => lists.promise });
    const { view } = await mountApp("/");
    await waitFor(() => expect(backend.sent("GET", "/lists")).toHaveLength(1));
    expect(view.container.querySelector(".boot-screen")).toBeTruthy();
    expect(view.container.querySelector(".app-shell")).toBeNull();

    lists.resolve({ lists: [] });
    await screen.findByText("Alpha");
    expect(view.container.querySelector(".boot-screen")).toBeNull();
  });

  it("shows the sign-in form with the reason when setup fails", async () => {
    fakeBackend({ "GET /setup": () => new Response("", { status: 503 }) });
    await mountApp("/");
    expect((await screen.findByRole("alert")).textContent).toContain(
      "HTTP 503",
    );
  });

  it("replaces the page with a loader for detail routes but never for explore", async () => {
    const document = deferred();
    fakeBackend({
      ...movie(1, "Alpha"),
      "GET /catalog/movie/1": () => document.promise,
    });
    const { router, view } = await mountApp("/");
    await screen.findByText("Alpha");
    expect(view.container.querySelector(".page-loader")).toBeNull();

    await router.push("/movie/1");
    await waitFor(() =>
      expect(view.container.querySelector(".page-loader")).toBeTruthy(),
    );
    expect(view.container.querySelector(".main-view")).toBeNull();
    document.resolve({ id: 1, title: "Alpha detail" });
    await screen.findByRole("heading", { name: "Alpha detail" });
    expect(view.container.querySelector(".page-loader")).toBeNull();

    await router.push("/");
    expect(view.container.querySelector(".page-loader")).toBeNull();
    expect(view.container.querySelector(".main-view")).toBeTruthy();
  });

  it("does not hold a detail page back while integrations are checked", async () => {
    const status = deferred();
    fakeBackend({
      ...movie(1, "Alpha"),
      "GET /integrations/status": () => status.promise,
    });
    await mountApp("/movie/1");
    await screen.findByRole("heading", { name: "Alpha" });
  });

  it("waits for integrations on the other pages", async () => {
    const status = deferred();
    const backend = fakeBackend({
      "GET /integrations/status": () => status.promise,
    });
    const { view } = await mountApp("/settings");
    await waitFor(() => expect(backend.sent("GET", "/lists")).toHaveLength(1));
    await new Promise((done) => setTimeout(done, 20));
    expect(view.container.querySelector(".boot-screen")).toBeTruthy();
    status.resolve({ integrations: {}, categories: {} });
    await screen.findByRole("heading", { name: "Settings" });
  });

  it("names the document after the page", async () => {
    fakeBackend(movie(1, "Alpha"));
    const { router } = await mountApp("/movie/1");
    await waitFor(() => expect(document.title).toBe("Alpha · Nestrr"));
    await router.push("/settings");
    await waitFor(() => expect(document.title).toBe("Settings · Nestrr"));
    await router.push("/nowhere");
    await waitFor(() =>
      expect(document.title).toBe("That page does not exist · Nestrr"),
    );
  });
});
