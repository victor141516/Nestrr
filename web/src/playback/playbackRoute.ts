import type { Episode, MediaSummary } from "../media/types";
import { queryString, type RouteQuery } from "../shared/routeQuery";

/** What can be played: a movie or an episode. */
export type Playable =
  { kind: "movie"; item: MediaSummary } | { kind: "episode"; item: Episode };

export function playbackRequested(query: RouteQuery): boolean {
  return queryString(query.play) === "1";
}

export function withoutPlayback(query: RouteQuery): RouteQuery {
  const next = { ...query };
  delete next.play;
  delete next.room;
  return next;
}

export function playbackQuery(
  query: RouteQuery,
  { kind, item }: Playable,
): RouteQuery {
  const next: RouteQuery = { ...query, play: "1" };
  delete next.room;
  if (kind === "episode") {
    next.season = String(item.season_number);
    next.episode = String(item.episode_number);
  }
  return next;
}
