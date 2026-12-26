import type { Episode } from "../media/types";
import type { Progress } from "../progress/progressStore";

type Known = {
  /** Undefined while it is being checked. */
  available: (episode: Episode) => boolean | undefined;
  progress: (episode: Episode) => Progress | undefined;
};

/**
 * The episode to go on with: the one left half way most recently, or the first
 * downloaded one after the last watched. Undefined while that is not known, and
 * null when there is nothing to play. Specials are only for whoever picks them.
 */
export function nextEpisode(
  episodes: readonly Episode[],
  complete: boolean,
  { available, progress }: Known,
): Episode | null | undefined {
  const regular = episodes
    .filter((episode) => episode.season_number > 0)
    .sort(
      (a, b) =>
        a.season_number - b.season_number ||
        a.episode_number - b.episode_number,
    );
  const updated = (episode: Episode) =>
    Date.parse(progress(episode)?.updatedAt || "") || 0;
  const [halfway] = regular
    .filter((episode) => {
      const known = progress(episode);
      return known?.started && !known.watched && available(episode);
    })
    .sort((a, b) => updated(b) - updated(a));
  if (halfway) return halfway;
  if (!complete || regular.some((episode) => available(episode) === undefined))
    return undefined;

  const watched = (episode: Episode) => Boolean(progress(episode)?.watched);
  const last = regular.map(watched).lastIndexOf(true);
  const pending = (episode: Episode) => available(episode) && !watched(episode);
  return (
    regular.slice(last + 1).find(pending) ||
    regular.find(pending) ||
    regular.find(available) ||
    null
  );
}
