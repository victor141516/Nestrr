import { computed, ref, type InjectionKey } from "vue";
import { mediaKey } from "../media/media";
import type { Episode } from "../media/types";
import { api } from "../shared/api/http";

export type Progress = {
  mediaType: "movie" | "episode";
  tmdbId: number;
  showTmdbId?: number;
  seasonNumber?: number;
  episodeNumber?: number;
  positionSeconds: number;
  durationSeconds: number;
  resumeSeconds: number;
  started: boolean;
  watched: boolean;
  audioLanguage?: string;
  subtitleLanguage?: string;
  subtitlesEnabled?: boolean;
  updatedAt: string;
};

export function progressPercent(progress?: Progress) {
  if (!progress) return 0;
  if (progress.watched) return 100;
  if (!progress.durationSeconds) return 0;
  const percent = (100 * progress.positionSeconds) / progress.durationSeconds;
  return Math.max(0, Math.min(100, percent));
}

const inProgress = (item: Progress) => item.started && !item.watched;

export function createProgressStore() {
  const items = ref<Progress[]>([]);
  const index = computed(
    () =>
      new Map(
        items.value.map((item) => [
          mediaKey(item.mediaType, item.tmdbId),
          item,
        ]),
      ),
  );
  const startedShows = computed(
    () =>
      new Set(
        items.value
          .filter((item) => item.mediaType === "episode" && inProgress(item))
          .map((item) => item.showTmdbId),
      ),
  );

  async function load() {
    const document = await api<{ items: Progress[] | null }>("/progress");
    items.value = document.items || [];
  }

  function progressFor(kind: string, id: number): Progress | undefined {
    return index.value.get(mediaKey(kind, id));
  }

  /** Whether a movie, or any episode of a show, was left half way. */
  function startedFor(kind: string, id: number): boolean {
    if (kind !== "movie") return startedShows.value.has(id);
    const progress = progressFor("movie", id);
    return Boolean(progress && inProgress(progress));
  }

  /** Records a saved row, unless a newer one is already known. */
  function upsert(saved: Progress) {
    const position = items.value.findIndex(
      (item) =>
        item.mediaType === saved.mediaType && item.tmdbId === saved.tmdbId,
    );
    const known = items.value[position];
    if (known && Date.parse(known.updatedAt) > Date.parse(saved.updatedAt))
      return;
    // Like the server's list, this one only holds titles that were played.
    const played = saved.started || saved.watched;
    if (!known && played) items.value.unshift(saved);
    else if (known && played) items.value[position] = saved;
    else if (known) items.value.splice(position, 1);
  }

  async function setEpisodeWatched(episode: Episode, watched: boolean) {
    upsert(
      await api<Progress>(`/progress/episode/${episode.id}/watched`, {
        method: "POST",
        body: JSON.stringify({
          watched,
          showTmdbId: episode.showId,
          seasonNumber: episode.season_number,
          episodeNumber: episode.episode_number,
        }),
      }),
    );
  }

  async function setEpisodesWatched(episodes: Episode[]) {
    const saved = await api<{ items: Progress[] | null }>(
      "/progress/episodes/watched",
      {
        method: "POST",
        body: JSON.stringify({
          watched: true,
          episodes: episodes.map((episode) => ({
            tmdbId: episode.id,
            showTmdbId: episode.showId,
            seasonNumber: episode.season_number,
            episodeNumber: episode.episode_number,
          })),
        }),
      },
    );
    saved.items?.forEach(upsert);
  }

  return {
    items,
    load,
    progressFor,
    setEpisodesWatched,
    setEpisodeWatched,
    startedFor,
    upsert,
  };
}

export type ProgressStore = ReturnType<typeof createProgressStore>;
export const progressKey: InjectionKey<ProgressStore> = Symbol("progress");
