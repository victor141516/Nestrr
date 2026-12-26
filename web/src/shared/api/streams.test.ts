import { afterEach, describe, expect, it, vi } from "vitest";
import { clearSession } from "./session";
import { streamAvailability, streamNDJSON } from "./streams";

afterEach(() => {
  clearSession();
  vi.unstubAllGlobals();
});

describe("streamNDJSON", () => {
  it("decodes newline-delimited JSON across network chunks", async () => {
    const encoder = new TextEncoder();
    const body = new ReadableStream<Uint8Array>({
      start(controller) {
        controller.enqueue(encoder.encode('{"status":"database_'));
        controller.enqueue(
          encoder.encode('search"}\n{"status":"saved","added":true}\n'),
        );
        controller.close();
      },
    });
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => new Response(body, { status: 200 })),
    );
    const events: unknown[] = [];

    await streamNDJSON("/lists/7/bulk-import", { method: "POST" }, (event) =>
      events.push(event),
    );

    expect(events).toEqual([
      { status: "database_search" },
      { status: "saved", added: true },
    ]);
  });
});

describe("streamAvailability", () => {
  it("asks for a hundred items at a time and reports each answer", async () => {
    const asked: { tmdbId: number }[][] = [];
    vi.stubGlobal(
      "fetch",
      vi.fn(async (url: string) => {
        const encoded = new URL(url, "http://nestrr.test").searchParams.get(
          "items",
        )!;
        expect(encoded).not.toMatch(/[+/=]/);
        const items = JSON.parse(
          atob(encoded.replace(/-/g, "+").replace(/_/g, "/")),
        );
        asked.push(items);
        return new Response(
          items
            .map(
              (item: object) =>
                `event: availability\ndata: ${JSON.stringify(item)}\n\n`,
            )
            .join(""),
        );
      }),
    );
    const items = Array.from({ length: 150 }, (_, tmdbId) => ({ tmdbId }));
    const received: unknown[] = [];

    await streamAvailability(items, (item) => received.push(item));

    expect(asked.map((batch) => batch.length)).toEqual([100, 50]);
    expect(received).toEqual(items);
  });
});
