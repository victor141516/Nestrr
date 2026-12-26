import { cleanup, render } from "@testing-library/vue";
import { createMemoryHistory, createRouter } from "vue-router";
import { vi } from "vitest";
import App from "../App.vue";
import { router as applicationRouter } from "../app/router";
import { clearSession } from "../shared/api/session";
import { createToast, reportErrors, toastKey } from "../shared/toast";

export type BackendRequest = {
  method: string;
  path: string;
  params: URLSearchParams;
  body: any;
  signal?: AbortSignal | null;
  token: string;
};
type Reply = unknown | Response | Promise<unknown>;
type Handler = Reply | ((request: BackendRequest) => Reply);

export const viewer = {
  id: 1,
  username: "viewer",
  isAdmin: true,
  language: "en-US",
  accentColor: "#ff624f",
};

export function deferred<T = unknown>() {
  let resolve!: (value: T) => void;
  const promise = new Promise<T>((done) => (resolve = done));
  return { promise, resolve };
}

export function failure(status: number, message: string, code = "failed") {
  return new Response(JSON.stringify({ error: { code, message } }), { status });
}

/** An SSE availability response for the inputs of an /availability/stream call. */
export function availabilityStream(
  request: BackendRequest,
  resolve: (input: any) => object,
) {
  const encoded = request.params.get("items")!;
  const binary = atob(encoded.replace(/-/g, "+").replace(/_/g, "/"));
  const bytes = Uint8Array.from(binary, (character) => character.charCodeAt(0));
  const inputs = JSON.parse(new TextDecoder().decode(bytes)) as any[];
  return new Response(
    inputs
      .map(
        (input) =>
          `event: availability\ndata: ${JSON.stringify({ ...input, available: false, path: "", ...resolve(input) })}\n\n`,
      )
      .join(""),
  );
}

export function playable(input: any) {
  return {
    available: true,
    playerUrl: `https://plarr.example/#/play/${input.kind}-${input.tmdbId}`,
    originalDownloadUrl: "https://plarr.example/download/original",
  };
}

const page = (results: object[]) => ({
  page: 1,
  total_pages: 1,
  total_results: results.length,
  results,
});

/**
 * A fake server at the fetch boundary. Handlers are looked up by
 * "METHOD /path"; tests override only the routes they are about.
 */
export function fakeBackend(overrides: Record<string, Handler> = {}) {
  const requests: BackendRequest[] = [];
  const handlers: Record<string, Handler> = {
    "GET /setup": { needsBootstrap: false, rottenTomatoesEnabled: true },
    "POST /auth/refresh": {
      accessToken: "token",
      expiresIn: 7200,
      user: viewer,
    },
    "POST /auth/logout": () => new Response(null, { status: 204 }),
    "GET /integrations/status": {
      integrations: {
        plarr: { configured: true, healthy: true },
        jackett: { configured: true, healthy: true },
        qbittorrent: { configured: true, healthy: true },
      },
      categories: { movie: "Movies", show: "Shows" },
    },
    "GET /lists": { lists: [] },
    "GET /list-memberships": { items: [] },
    "GET /progress": { items: [] },
    "GET /availability/stream": (request: BackendRequest) =>
      availabilityStream(request, () => ({})),
    "POST /availability/check": ({ body }: BackendRequest) => ({
      items: body.items.map((input: any) => ({
        ...input,
        path: "",
        available: false,
      })),
    }),
    "GET /catalog/discover/movie": page([{ id: 1, title: "Alpha" }]),
    "GET /catalog/discover/tv": page([{ id: 7, name: "Saga" }]),
    "POST /playback/events": {},
    ...overrides,
  };
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL, init: RequestInit = {}) => {
      const url = new URL(String(input), "http://nestrr.test");
      const request: BackendRequest = {
        method: init.method || "GET",
        path: url.pathname.replace("/api/v1", ""),
        params: url.searchParams,
        body: init.body ? JSON.parse(String(init.body)) : undefined,
        signal: init.signal,
        token: (new Headers(init.headers).get("Authorization") || "").slice(7),
      };
      requests.push(request);
      const handler = handlers[`${request.method} ${request.path}`];
      const reply = await (typeof handler === "function"
        ? handler(request)
        : handler);
      if (request.signal?.aborted)
        throw new DOMException("Aborted", "AbortError");
      if (reply instanceof Response) return reply;
      return reply === undefined
        ? failure(404, `No handler for ${request.method} ${request.path}`)
        : new Response(JSON.stringify(reply));
    }),
  );
  return {
    handlers,
    requests,
    sent: (method: string, path: string) =>
      requests.filter((item) => item.method === method && item.path === path),
  };
}

export async function mountApp(path: string) {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: applicationRouter.options.routes,
  });
  await router.push(path);
  await router.isReady();
  const toast = createToast();
  const errors = vi.spyOn(console, "error").mockImplementation(() => {});
  const view = render(App, {
    global: {
      plugins: [router],
      provide: { [toastKey as symbol]: toast },
      config: { errorHandler: reportErrors(toast) },
    },
  });
  return { errors, router, view };
}

export function resetApp() {
  cleanup();
  clearSession();
  sessionStorage.clear();
  vi.useRealTimers();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
}

let eventNumber = 0;
/** Delivers a message exactly as the embedded Plarr frame would. */
export function sendPlayerEvent(type: string, fields: object = {}) {
  const frame = document.querySelector<HTMLIFrameElement>(
    "iframe.player-frame",
  );
  if (!frame) throw new Error("The player is not open");
  window.dispatchEvent(
    new MessageEvent("message", {
      origin: new URL(frame.src).origin,
      source: frame.contentWindow,
      data: {
        source: "plarr",
        version: 1,
        eventId: `event-${++eventNumber}`,
        sessionId: "session-1",
        type,
        mediaPath: "film.mkv",
        positionSeconds: 100,
        durationSeconds: 1000,
        paused: false,
        occurredAt: "2026-08-31T00:00:00.000Z",
        ...fields,
      },
    }),
  );
}

export function playerParams() {
  const frame = document.querySelector<HTMLIFrameElement>(
    "iframe.player-frame",
  );
  return frame
    ? new URLSearchParams(new URL(frame.src).hash.split("?")[1])
    : null;
}
