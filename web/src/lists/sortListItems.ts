import type { ListDirection, ListSort } from "./listViewState";
import type { MediaListItem } from "./mediaLists";

function sortValue(item: MediaListItem, sort: ListSort): string | number {
  if (sort === "title") return item.title.toLocaleLowerCase();
  if (sort === "releaseDate") return item.releaseDate || "";
  if (sort === "rating")
    return (item.voteCount || 0) >= 100 ? item.voteAverage || 0 : -1;
  if (sort === "popularity") return item.popularity || 0;
  if (sort === "runtime") return item.runtime || 0;
  return item.addedAt || "";
}

/** Mirrors the server's ordering for items added while a list is open. */
export function sortListItems(
  items: MediaListItem[],
  sort: ListSort,
  direction: ListDirection,
) {
  const multiplier = direction === "asc" ? 1 : -1;
  return [...items].sort((left, right) => {
    const a = sortValue(left, sort);
    const b = sortValue(right, sort);
    return (
      multiplier *
      (typeof a === "string" && typeof b === "string"
        ? a.localeCompare(b)
        : Number(a) - Number(b))
    );
  });
}
