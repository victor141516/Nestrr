import { beforeEach, describe, expect, it, vi } from "vitest";
import { api } from "../shared/api/http";
import { useFilterOptions } from "./useFilterOptions";

vi.mock("../shared/api/http", () => ({ api: vi.fn() }));

const paths = () => vi.mocked(api).mock.calls.map(([path]) => path);

describe("filter options", () => {
  beforeEach(() => {
    vi.mocked(api).mockReset();
    vi.mocked(api).mockImplementation(async (path) =>
      path.includes("/genre/")
        ? { genres: [{ id: 1, name: path }] }
        : [
            { iso_3166_1: "US", english_name: "United States" },
            { iso_3166_1: "FR", english_name: "France" },
          ],
    );
  });

  it("loads once per media type and countries once per language", async () => {
    const options = useFilterOptions();
    await Promise.all([
      options.ensure("movie", "en-US"),
      options.ensure("movie", "en-US"),
    ]);
    await options.ensure("tv", "en-US");
    expect(paths()).toEqual([
      "/catalog/genre/movie/list?language=en-US",
      "/catalog/configuration/countries?language=en-US",
      "/catalog/genre/tv/list?language=en-US",
    ]);
    expect(
      options.countries.value.map((country) => country.iso_3166_1),
    ).toEqual(["FR", "US"]);
  });

  it("loads again in another language", async () => {
    const options = useFilterOptions();
    await options.ensure("movie", "en-US");
    vi.mocked(api).mockClear();
    await options.ensure("movie", "es-ES");
    expect(paths()).toEqual([
      "/catalog/genre/movie/list?language=es-ES",
      "/catalog/configuration/countries?language=es-ES",
    ]);
    expect(options.genres.value[0]?.name).toContain("es-ES");
  });

  it("tries again after a failure", async () => {
    const options = useFilterOptions();
    vi.mocked(api).mockRejectedValueOnce(new Error("TMDB is down"));
    await expect(options.ensure("movie", "en-US")).rejects.toThrow(
      "TMDB is down",
    );
    expect(options.loading.value).toBe(false);
    await options.ensure("movie", "en-US");
    expect(options.genres.value).toHaveLength(1);
  });
});
