import { fireEvent, screen, waitFor } from "@testing-library/vue";
import { afterEach, describe, expect, it } from "vitest";
import {
  deferred,
  failure,
  fakeBackend,
  mountApp,
  resetApp,
  type BackendRequest,
} from "../testing/appHarness";

afterEach(resetApp);

const favorites = {
  id: 1,
  systemKey: "favorites",
  name: "Favorites",
  color: "coral",
  icon: "heart",
  itemCount: 2,
};
const custom = {
  id: 4,
  name: "Noir",
  color: "teal",
  icon: "list",
  itemCount: 1,
};
const film = {
  mediaType: "movie",
  tmdbId: 1,
  title: "Alpha",
  addedAt: "2026-01-02T03:04:05Z",
};
const membership = {
  listId: 1,
  systemKey: "favorites",
  mediaType: "movie",
  tmdbId: 1,
  addedAt: film.addedAt,
};
const lists = {
  "GET /lists": { lists: [favorites, custom] },
  "GET /list-memberships": { items: [membership] },
  "GET /lists/1/items": ({ params }: BackendRequest) => ({
    list: favorites,
    items:
      params.get("mediaType") === "tv"
        ? [{ mediaType: "tv", tmdbId: 7, title: "Saga" }]
        : [film],
  }),
};

describe("list page", () => {
  it("canonicalises the URL and keeps the list while another type loads", async () => {
    const shows = deferred();
    const backend = fakeBackend({
      ...lists,
      "GET /lists/1/items": ({ params }: BackendRequest) =>
        params.get("mediaType") === "tv"
          ? shows.promise
          : { list: favorites, items: [film] },
    });
    const { router } = await mountApp("/lists/1");
    await screen.findByText("Alpha");
    expect(router.currentRoute.value.query).toEqual({
      type: "Movies",
      sort: "addedAt",
      direction: "desc",
    });
    expect(backend.sent("GET", "/lists/1/items")).toHaveLength(1);

    await fireEvent.click(screen.getByRole("button", { name: "Shows" }));
    await waitFor(() =>
      expect(backend.sent("GET", "/lists/1/items")).toHaveLength(2),
    );
    expect(screen.getByText("Alpha")).toBeTruthy();
    shows.resolve({
      list: favorites,
      items: [{ mediaType: "tv", tmdbId: 7, title: "Saga" }],
    });
    await screen.findByText("Saga");
    expect(screen.queryByText("Alpha")).toBeNull();
    expect(backend.sent("GET", "/lists")).toHaveLength(1);
  });

  it("keeps a removed row for two seconds and its date when it is added back", async () => {
    const backend = fakeBackend({
      ...lists,
      "DELETE /lists/1/items/movie/1": () => {
        backend.handlers["GET /list-memberships"] = { items: [] };
        return new Response(null, { status: 204 });
      },
      "POST /lists/1/items": () => {
        backend.handlers["GET /list-memberships"] = { items: [membership] };
        return new Response(null, { status: 204 });
      },
    });
    const { view } = await mountApp("/lists/1");
    const favorite = () => screen.getByRole("button", { name: "Favorites" });
    await screen.findByText("Alpha");
    await fireEvent.click(favorite());
    await screen.findByText("Removed from list");
    await waitFor(() =>
      expect(view.container.querySelector(".pending-removal")).toBeTruthy(),
    );
    await fireEvent.click(favorite());
    await screen.findByText("Added to list");
    expect(view.container.querySelector(".pending-removal")).toBeNull();
    expect(backend.sent("POST", "/lists/1/items")[0]?.body).toMatchObject({
      tmdbId: 1,
      addedAt: film.addedAt,
    });

    await waitFor(() =>
      expect(favorite().getAttribute("aria-pressed")).toBe("true"),
    );
    await fireEvent.click(favorite());
    await waitFor(() => expect(screen.queryByText("Alpha")).toBeNull(), {
      timeout: 3_000,
    });
  }, 10_000);

  it("marks a removed row without waiting for the lists to reload", async () => {
    const reload = deferred();
    const backend = fakeBackend({
      ...lists,
      "DELETE /lists/1/items/movie/1": () => {
        backend.handlers["GET /lists"] = () => reload.promise;
        backend.handlers["GET /list-memberships"] = { items: [] };
        return new Response(null, { status: 204 });
      },
    });
    const { view } = await mountApp("/lists/1");
    await screen.findByText("Alpha");
    await fireEvent.click(screen.getByRole("button", { name: "Favorites" }));
    await waitFor(() =>
      expect(view.container.querySelector(".pending-removal")).toBeTruthy(),
    );
    const favorite = screen.getByRole("button", { name: "Favorites" });
    expect(favorite.hasAttribute("disabled")).toBe(true);
    expect(screen.queryByText("Removed from list")).toBeNull();
    reload.resolve(lists["GET /lists"]);
    await screen.findByText("Removed from list");
  });

  it("reports a failed change and leaves the list as it was", async () => {
    fakeBackend({
      ...lists,
      "DELETE /lists/1/items/movie/1": () => failure(500, "Storage is full"),
    });
    await mountApp("/lists/1");
    await screen.findByText("Alpha");
    await fireEvent.click(screen.getByRole("button", { name: "Favorites" }));
    await screen.findByText("Storage is full");
    expect(
      screen
        .getByRole("button", { name: "Favorites" })
        .getAttribute("aria-pressed"),
    ).toBe("true");
  });

  it("offers a retry when the list cannot be loaded", async () => {
    const backend = fakeBackend({
      ...lists,
      "GET /lists/1/items": () => failure(500, "Database is locked"),
    });
    await mountApp("/lists/1");
    const alert = await screen.findByRole("alert");
    expect(alert.textContent).toContain("Database is locked");
    backend.handlers["GET /lists/1/items"] = { list: favorites, items: [film] };
    await fireEvent.click(screen.getByRole("button", { name: "Retry" }));
    await screen.findByText("Alpha");
    expect(screen.queryByRole("alert")).toBeNull();
  });
});

describe("bulk import", () => {
  it("adds each saved title to the open list and its count at once", async () => {
    const finish = deferred<void>();
    const backend = fakeBackend({
      ...lists,
      "POST /lists/1/bulk-import": () => {
        const encoder = new TextEncoder();
        return new Response(
          new ReadableStream<Uint8Array>({
            async start(controller) {
              const saved = {
                index: 0,
                input: "Beta",
                status: "saved",
                added: true,
                item: { ...film, tmdbId: 2, title: "Beta" },
              };
              controller.enqueue(encoder.encode(`${JSON.stringify(saved)}\n`));
              await finish.promise;
              controller.enqueue(encoder.encode('{"status":"complete"}\n'));
              controller.close();
            },
          }),
        );
      },
    });
    const { view } = await mountApp("/lists/1");
    await screen.findByText("Alpha");
    await fireEvent.click(screen.getByRole("button", { name: "Bulk add" }));
    await fireEvent.update(
      screen.getByRole("textbox", { name: "Titles" }),
      "Beta",
    );
    await fireEvent.click(
      view.container.querySelector(".bulk-import-actions .primary")!,
    );
    await waitFor(() =>
      expect(view.container.querySelectorAll(".list-media-row")).toHaveLength(
        2,
      ),
    );
    expect(
      view.container.querySelector(".section-heading p")?.textContent,
    ).toBe("3 Titles");
    expect(backend.sent("GET", "/lists")).toHaveLength(1);
    finish.resolve();
    await waitFor(() => expect(backend.sent("GET", "/lists")).toHaveLength(2));
  });
});

describe("list editor", () => {
  it("stays open and says why a list could not be created", async () => {
    fakeBackend({
      ...lists,
      "POST /lists": () => failure(409, "That name is taken"),
    });
    await mountApp("/lists");
    await fireEvent.click(
      await screen.findByRole("button", { name: "New list" }),
    );
    await fireEvent.update(screen.getByLabelText(/List name/), "Noir");
    await fireEvent.submit(document.querySelector(".dialog-form")!);
    await screen.findByText("That name is taken");
    expect(screen.getByRole("dialog")).toBeTruthy();
  });

  it("renames the open list and leaves it after deleting it", async () => {
    const backend = fakeBackend({
      ...lists,
      "GET /lists/4/items": { list: custom, items: [] },
      "PATCH /lists/4": () => {
        const renamed = { ...custom, name: "Thrillers" };
        backend.handlers["GET /lists"] = { lists: [favorites, renamed] };
        backend.handlers["GET /lists/4/items"] = { list: renamed, items: [] };
        return new Response(null, { status: 204 });
      },
      "DELETE /lists/4": () => {
        backend.handlers["GET /lists"] = { lists: [favorites] };
        return new Response(null, { status: 204 });
      },
    });
    const { router } = await mountApp("/lists/4");
    await screen.findByRole("heading", { name: "Noir" });
    await fireEvent.click(screen.getByRole("button", { name: "Rename" }));
    await fireEvent.update(screen.getByLabelText(/List name/), "Thrillers");
    await fireEvent.submit(document.querySelector(".dialog-form")!);
    await screen.findByRole("heading", { name: "Thrillers" });
    expect(backend.sent("PATCH", "/lists/4")[0]?.body).toEqual({
      name: "Thrillers",
    });

    await fireEvent.click(screen.getByRole("button", { name: "Delete" }));
    await fireEvent.submit(document.querySelector(".dialog-form")!);
    await waitFor(() => expect(router.currentRoute.value.path).toBe("/lists"));
    await waitFor(() => expect(screen.queryByText("Thrillers")).toBeNull());
    expect(screen.queryByRole("dialog")).toBeNull();
  });
});
