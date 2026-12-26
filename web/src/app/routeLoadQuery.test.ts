import { describe, expect, it } from "vitest";
import { routeLoadQuery } from "./useRouteLoader";

describe("route load query", () => {
  it("does not reload a TV detail when only playback selection changes", () => {
    expect(
      routeLoadQuery("/tv/42", {
        play: "1",
        season: "2",
        episode: "7",
        source: "library",
      }),
    ).toEqual({ source: "library" });
  });

  it("lets recommendations react to media type without reloading the route shell", () => {
    expect(
      routeLoadQuery("/recommendations", {
        type: "Shows",
        source: "navigation",
      }),
    ).toEqual({ source: "navigation" });
  });

  it("lets list controls react without reloading the route shell", () => {
    expect(
      routeLoadQuery("/lists/4", {
        type: "Shows",
        sort: "rating",
        direction: "asc",
        source: "navigation",
      }),
    ).toEqual({ source: "navigation" });
  });

  it("leaves every query change on the root to the explore page", () => {
    expect(routeLoadQuery("/", { type: "Shows", sort: "title" })).toEqual({});
  });
});
