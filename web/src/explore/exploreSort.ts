import { mediaTitle } from "../media/media";
import type { CatalogMediaType } from "../media/mediaType";
import type { MediaSummary } from "../media/types";

export type ExploreSort = "popularity" | "release" | "rating" | "title";

/** Ratings with fewer votes than this say little about a title. */
export const minimumRatingVotes = 100;

/** TMDB's sort_by value for a discover request. */
export function discoverSortBy(sort: ExploreSort, kind: CatalogMediaType) {
  if (sort === "release")
    return kind === "movie"
      ? "primary_release_date.desc"
      : "first_air_date.desc";
  if (sort === "rating") return "vote_average.desc";
  if (sort === "title")
    return kind === "movie" ? "original_title.asc" : "original_name.asc";
  return "popularity.desc";
}

function sortValue(media: MediaSummary, sort: ExploreSort, minVotes: number) {
  if (sort === "title") return mediaTitle(media).toLocaleLowerCase();
  if (sort === "release")
    return media.release_date || media.first_air_date || "";
  if (sort === "popularity") return Number(media.popularity) || 0;
  if (minVotes && !(Number(media.vote_count) >= minVotes)) return -1;
  return Number(media.vote_average) || 0;
}

/** Sorts a copy; titles below `minVotes` rank last when sorting by rating. */
export function sortMedia<T extends MediaSummary>(
  media: readonly T[],
  sort: ExploreSort,
  minVotes = 0,
): T[] {
  const direction = sort === "title" ? 1 : -1;
  return [...media].sort((a, b) => {
    const left = sortValue(a, sort, minVotes);
    const right = sortValue(b, sort, minVotes);
    return left < right ? -direction : left > right ? direction : 0;
  });
}
