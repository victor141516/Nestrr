import { beforeEach, describe, expect, it, vi } from "vitest";
import { api } from "../shared/api/http";
import { entityCatalogs } from "./entityCatalog";

vi.mock("../shared/api/http", () => ({ api: vi.fn() }));

const { signal } = new AbortController();

describe("entity catalogs", () => {
  beforeEach(() => vi.mocked(api).mockReset());

  it.each([
    ["person", "people"],
    ["company", "companies"],
  ] as const)(
    "publishes local %s matches first and keeps their description",
    async (kind, path) => {
      vi.mocked(api)
        .mockResolvedValueOnce({
          results: [
            { id: 1, name: "Local first" },
            { id: 2, name: "Shared local" },
          ],
        })
        .mockResolvedValueOnce({
          results: [
            { id: 2, name: "Shared remote" },
            { id: 3, name: "Remote only" },
          ],
        });
      const published: string[][] = [];
      await entityCatalogs[kind].suggest("ab", signal, (options) =>
        published.push(options.map((option) => option.name)),
      );
      expect(published).toEqual([
        ["Local first", "Shared local"],
        ["Local first", "Shared local", "Remote only"],
      ]);
      expect(vi.mocked(api).mock.calls).toEqual([
        [`/${path}/search?q=ab&phase=local&limit=12`, { signal }],
        [`/${path}/search?q=ab&phase=remote&limit=12`, { signal }],
      ]);
    },
  );

  it("lets later keyword matches replace earlier ones in place", async () => {
    vi.mocked(api)
      .mockResolvedValueOnce({
        results: [
          { id: 1, name: "hero" },
          { id: 2, name: "hero team" },
        ],
      })
      .mockResolvedValueOnce({
        results: [
          { id: 1, name: "Hero" },
          { id: 3, name: "superhero" },
        ],
      });
    const publish = vi.fn();
    await entityCatalogs.keyword.suggest("hero", signal, publish);
    expect(publish).toHaveBeenLastCalledWith([
      { id: 1, name: "Hero" },
      { id: 2, name: "hero team" },
      { id: 3, name: "superhero" },
    ]);
  });

  it("resolves each valid identifier once and asks for nothing else", async () => {
    vi.mocked(api).mockResolvedValue({ results: [] });
    await entityCatalogs.person.resolve([7, 7, -1, 9], signal);
    await entityCatalogs.person.resolve([], signal);
    expect(vi.mocked(api).mock.calls).toEqual([
      ["/people/search?ids=7,9", { signal }],
    ]);
  });
});
