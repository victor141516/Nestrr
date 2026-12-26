import { describe, expect, it } from "vitest";
import { tr } from "./index";

describe("interface language fallback", () => {
  it("uses Spanish for Spanish locales", () =>
    expect(tr("es-ES", "explore")).toBe("Explorar"));
  it("falls back to English for unsupported locales", () =>
    expect(tr("pt-PT", "explore")).toBe("Explore"));
  it("uses the qBittorrent category name for shows in English", () =>
    expect(tr("en-US", "shows")).toBe("Shows"));
});
