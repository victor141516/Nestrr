import type { CatalogMediaType } from "../media/mediaType";

const MOVIE_US_AGES: Record<string, number> = {
  G: 0,
  PG: 10,
  "PG-13": 13,
  R: 17,
  "NC-17": 18,
};
const TV_US_AGES: Record<string, number> = {
  "TV-Y": 0,
  "TV-Y7": 7,
  "TV-G": 10,
  "TV-PG": 12,
  "TV-14": 14,
  "TV-MA": 18,
};

export type RatedDetails = {
  release_dates?: {
    results?: {
      iso_3166_1: string;
      release_dates?: { certification: string }[];
    }[];
  };
  content_ratings?: { results?: { iso_3166_1: string; rating: string }[] };
};

/** The strictest US rating as an age, or null when there is none. */
export function usAgeFromDetails(
  details: RatedDetails,
  kind: CatalogMediaType,
): number | null {
  if (kind === "movie") {
    const releases = details.release_dates?.results?.find(
      (item) => item.iso_3166_1 === "US",
    )?.release_dates;
    const ages = (releases || []).flatMap(
      (item) => MOVIE_US_AGES[item.certification] ?? [],
    );
    return ages.length ? Math.max(...ages) : null;
  }
  const rating = details.content_ratings?.results?.find(
    (item) => item.iso_3166_1 === "US",
  )?.rating;
  return TV_US_AGES[rating || ""] ?? null;
}
