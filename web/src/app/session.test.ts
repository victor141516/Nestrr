import { fireEvent, screen, waitFor } from "@testing-library/vue";
import { afterEach, describe, expect, it, vi } from "vitest";
import {
  deferred,
  failure,
  fakeBackend,
  mountApp,
  resetApp,
  viewer,
} from "../testing/appHarness";

afterEach(resetApp);

const run = {
  state: "running",
  phase: "discovery",
  usersScanned: 0,
  signals: { genres: 0, keywords: 0, actors: 0, directors: 0, companies: 0 },
  discovery: { total: 1, done: 0, failed: 0 },
  hydration: { total: 0, done: 0, failed: 0 },
  catalogCount: 0,
  pending: 0,
};
const member = { ...viewer, id: 2, username: "member", isAdmin: false };
const administration = {
  "GET /admin/users": { users: [viewer, member] },
  "GET /admin/state": {
    config: { tmdbConfigured: true },
    counts: { metadata: 1, image_assets: 2, progress: 3 },
  },
  "GET /admin/recommendations/catalog": { ...run, state: "idle" },
};

describe("changing user", () => {
  it("never shows the previous user's titles to the next one", async () => {
    const watching = {
      mediaType: "movie",
      tmdbId: 9,
      started: true,
      watched: false,
      positionSeconds: 5,
      durationSeconds: 10,
    };
    const lists = deferred();
    let impersonating = false;
    const backend = fakeBackend({
      ...administration,
      "GET /progress": { items: [watching] },
      "GET /catalog/movie/9": { id: 9, title: "Private film" },
      "POST /admin/users/2/impersonate": () => {
        impersonating = true;
        return {
          accessToken: "member",
          expiresIn: 7200,
          user: member,
          impersonating: true,
        };
      },
    });
    const { router } = await mountApp("/");
    await screen.findByText("Private film");
    await router.push("/admin");
    const button = await screen.findByRole("button", { name: "View as user" });
    backend.handlers["GET /progress"] = { items: [] };
    backend.handlers["GET /lists"] = () =>
      impersonating ? lists.promise : { lists: [] };
    await fireEvent.click(button);
    await screen.findByText("Return to administrator");
    const after = backend.requests.slice(
      backend.requests.findIndex(({ path }) => path.endsWith("/impersonate")) +
        1,
    );
    expect(after.length).toBeGreaterThan(0);
    expect(after.filter(({ token }) => token !== "member")).toEqual([]);
    expect(router.currentRoute.value.path).toBe("/");
    expect(screen.queryByText("Private film")).toBeNull();
    lists.resolve({ lists: [] });
    await screen.findByText("Alpha");
    expect(
      backend.requests.filter(
        ({ path, token }) => path === "/lists" && token === "member",
      ),
    ).toHaveLength(1);
  });

  it("reports a failed impersonation", async () => {
    fakeBackend({
      ...administration,
      "POST /admin/users/2/impersonate": () => failure(409, "User is locked"),
    });
    await mountApp("/admin");
    await fireEvent.click(
      await screen.findByRole("button", { name: "View as user" }),
    );
    await screen.findByText("User is locked");
  });
});

describe("administration polling", () => {
  it("survives a failed poll and stops when the page is left", async () => {
    let polls = 0;
    const backend = fakeBackend({
      ...administration,
      "GET /admin/recommendations/catalog": () =>
        ++polls === 2 ? failure(503, "Busy") : run,
    });
    const { router } = await mountApp("/admin");
    await screen.findByRole("button", { name: "Running" });
    const polled = () =>
      backend.sent("GET", "/admin/recommendations/catalog").length;
    await waitFor(() => expect(polled()).toBeGreaterThanOrEqual(3), {
      timeout: 4_000,
    });
    await router.push("/settings");
    await screen.findByRole("heading", { name: "Settings" });
    const left = polled();
    await new Promise((done) => setTimeout(done, 1_200));
    expect(polled()).toBe(left);
  }, 10_000);
});

describe("settings", () => {
  it("reports a failure to save", async () => {
    fakeBackend({
      "PATCH /me/settings": () => failure(500, "Settings are read-only"),
    });
    await mountApp("/settings");
    await fireEvent.click(
      await screen.findByRole("button", { name: "Save changes" }),
    );
    await screen.findByText("Settings are read-only");
  });

  it("reloads the application in the language that was saved", async () => {
    fakeBackend({
      "PATCH /me/settings": { ...viewer, language: "es-ES" },
    });
    await mountApp("/settings");
    await fireEvent.click(
      await screen.findByRole("button", { name: "Save changes" }),
    );
    await screen.findByRole("heading", { name: "Ajustes" });
  });
});

describe("signing in", () => {
  it("goes straight to the page that was asked for", async () => {
    const lists = deferred();
    const backend = fakeBackend({
      "POST /auth/refresh": () => failure(401, "No session"),
      "POST /auth/login": {
        accessToken: "token",
        expiresIn: 7200,
        user: viewer,
      },
      "GET /lists": () => lists.promise,
    });
    const { router, view } = await mountApp("/lists");
    await fireEvent.update(await screen.findByLabelText("Username"), "viewer");
    await fireEvent.update(screen.getByLabelText("Password"), "password-123");
    await fireEvent.submit(view.container.querySelector("form")!);
    await waitFor(() =>
      expect(view.container.querySelector(".page-loader")).toBeTruthy(),
    );
    expect(view.container.querySelector(".boot-screen")).toBeNull();
    lists.resolve({ lists: [] });
    await screen.findByRole("button", { name: "New list" });
    expect(router.currentRoute.value.path).toBe("/lists");
    expect(backend.sent("POST", "/auth/login")[0]?.body).toMatchObject({
      username: "viewer",
      password: "password-123",
    });
  });

  it("loads the page that was asked for only once", async () => {
    const backend = fakeBackend({
      ...administration,
      "POST /auth/refresh": () => failure(401, "No session"),
      "POST /auth/login": {
        accessToken: "token",
        expiresIn: 7200,
        user: viewer,
      },
    });
    const { view } = await mountApp("/admin");
    await screen.findByLabelText("Username");
    await fireEvent.submit(view.container.querySelector("form")!);
    await screen.findByRole("heading", { name: "Server status" });
    expect(backend.sent("GET", "/admin/users")).toHaveLength(1);
    expect(backend.sent("GET", "/lists")).toHaveLength(1);
  });

  it("explains a rejected password on the form", async () => {
    fakeBackend({
      "POST /auth/refresh": () => failure(401, "No session"),
      "POST /auth/login": () => failure(401, "Wrong password"),
    });
    const { view } = await mountApp("/");
    await screen.findByLabelText("Username");
    await fireEvent.submit(view.container.querySelector("form")!);
    expect((await screen.findByRole("alert")).textContent).toContain(
      "Wrong password",
    );
  });
});

describe("signing out", () => {
  it("returns to the sign-in form at the root", async () => {
    fakeBackend();
    const { router } = await mountApp("/settings");
    await fireEvent.click(await screen.findByRole("button", { name: "V" }));
    await fireEvent.click(screen.getByRole("menuitem", { name: "Sign out" }));
    await screen.findByRole("heading", { name: "Sign in" });
    await vi.waitFor(() => expect(router.currentRoute.value.path).toBe("/"));
  });
});
