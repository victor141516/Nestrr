import { shallowRef, type InjectionKey } from "vue";
import { mediaTitle } from "../media/media";
import type { MediaSummary } from "../media/types";
import { api } from "../shared/api/http";
import { session } from "../shared/api/session";
import type { Progress, ProgressStore } from "./progressStore";

export type ContinueItem = {
  progress: Progress;
  title: string;
  episodeTitle?: string;
  imagePath?: string | null;
  to: string;
};

type EpisodeDocument = { name?: string; still_path?: string | null };

const shownTitles = 8;

export function createContinueWatchingStore(progress: ProgressStore) {
  const items = shallowRef<ContinueItem[]>([]);

  async function describe(
    item: Progress,
    showDetails: (id: number) => Promise<MediaSummary>,
  ): Promise<ContinueItem | null> {
    const language = `language=${session.user?.language}`;
    if (item.mediaType === "movie") {
      const movie = await api<MediaSummary>(
        `/catalog/movie/${item.tmdbId}?${language}`,
      );
      return {
        progress: item,
        title: mediaTitle(movie),
        imagePath: movie.backdrop_path || movie.poster_path,
        to: `/movie/${item.tmdbId}`,
      };
    }
    const { showTmdbId, seasonNumber, episodeNumber } = item;
    if (!showTmdbId) return null;
    const [show, episode] = await Promise.all([
      showDetails(showTmdbId),
      api<EpisodeDocument>(
        `/catalog/tv/${showTmdbId}/season/${seasonNumber}/episode/${episodeNumber}?${language}`,
      ),
    ]);
    return {
      progress: item,
      title: mediaTitle(show),
      episodeTitle: episode.name,
      imagePath: episode.still_path || show.backdrop_path || show.poster_path,
      to: `/tv/${showTmdbId}?season=${seasonNumber}&episode=${episodeNumber}`,
    };
  }

  /** Describes the titles left half way; one that fails is left out. */
  async function load() {
    const shows = new Map<number, Promise<MediaSummary>>();
    const showDetails = (id: number) => {
      const known = shows.get(id);
      if (known) return known;
      const request = api<MediaSummary>(
        `/catalog/tv/${id}?language=${session.user?.language}`,
      );
      shows.set(id, request);
      return request;
    };
    const described = await Promise.all(
      progress.items.value
        .filter((item) => item.started && !item.watched)
        .slice(0, shownTitles)
        .map((item) => describe(item, showDetails).catch(() => null)),
    );
    items.value = described.filter((item) => item !== null);
  }

  return { items, load };
}

export type ContinueWatchingStore = ReturnType<
  typeof createContinueWatchingStore
>;
export const continueWatchingKey: InjectionKey<ContinueWatchingStore> =
  Symbol("continue watching");
