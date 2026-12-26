import { computed, ref } from "vue";
import type { AvailabilityStore } from "../availability/availabilityStore";
import { mediaKey, mediaTitle } from "../media/media";
import type { Episode } from "../media/types";
import { api } from "../shared/api/http";
import { errorMessage } from "../shared/errorMessage";
import {
  useLatestRequest,
  type LatestRequest,
} from "../shared/useLatestRequest";
import type { MediaDetail, Season } from "./mediaDetail";

export type SeasonView = {
  season: Season;
  open: boolean;
  loading: boolean;
  loaded: boolean;
  error: string;
  episodes: Episode[];
};

/** The seasons of the show on screen and what is known of their episodes. */
export function useSeasons(availability: AvailabilityStore) {
  const seasons = ref<SeasonView[]>([]);
  const allEpisodes = computed(() =>
    seasons.value.flatMap((season) => season.episodes),
  );
  const shows = useLatestRequest();
  let show: { document: MediaDetail; request: LatestRequest } | null = null;

  function clear() {
    shows.invalidate();
    show = null;
    seasons.value = [];
  }

  function open(document: MediaDetail, openSeason: number) {
    const request = shows.begin();
    show = { document, request };
    seasons.value = (document.seasons || [])
      .filter((season) => season.season_number >= 0)
      .map((season) => ({
        season,
        open: openSeason > 0 && season.season_number === openSeason,
        loading: false,
        loaded: false,
        error: "",
        episodes: [],
      }));
    const visible = seasons.value.find((view) => view.open);
    if (visible) void loadEpisodes(visible);
    // Let Vue paint the lightweight season list first. The next task starts all
    // season requests together so collapsed rows gain availability information
    // without making the initial detail page wait for them.
    window.setTimeout(() => {
      if (!request.isLatest()) return;
      for (const view of seasons.value) void loadEpisodes(view);
    }, 0);
  }

  /** Never rejects: a failure is kept in the season, to be retried there. */
  async function loadEpisodes(view: SeasonView) {
    if (!show || view.loaded || view.loading) return;
    const { document, request } = show;
    const { signal } = request;
    view.loading = true;
    view.error = "";
    try {
      const season = await api<{
        episodes?: Omit<Episode, "show" | "showId">[];
      }>(`/catalog/tv/${document.id}/season/${view.season.season_number}`, {
        signal,
      });
      if (!request.isLatest()) return;
      view.episodes = (season.episodes || []).map((episode) => ({
        ...episode,
        show: mediaTitle(document),
        showId: document.id,
        showOriginalName: document.original_name,
        showOriginalLanguage: document.original_language,
      }));
      view.loaded = true;
    } catch (reason) {
      if (request.isLatest())
        view.error = errorMessage(reason, "episodesLoadFailed");
    } finally {
      view.loading = false;
    }
    // Whatever stays unknown is shown as still being checked.
    if (request.isLatest() && view.loaded)
      await availability.checkEpisodes(view.episodes, signal).catch(() => {});
  }

  function toggle(view: SeasonView, isOpen: boolean) {
    view.open = isOpen;
    if (isOpen) void loadEpisodes(view);
  }

  /** How much of a loaded season is downloaded. */
  function summary(view: SeasonView) {
    const known = view.episodes.map(
      (episode) =>
        availability.availability[mediaKey("episode", episode.id)]?.available,
    );
    const available = known.filter(Boolean).length;
    const state = known.includes(undefined)
      ? "checking"
      : available === 0
        ? "none"
        : available === known.length
          ? "complete"
          : "partial";
    return { state, available } as const;
  }

  return { allEpisodes, clear, loadEpisodes, open, seasons, summary, toggle };
}
