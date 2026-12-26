import { computed, shallowRef, type InjectionKey } from "vue";
import type { RouteLocationNormalizedLoaded } from "vue-router";
import type { AvailabilityStore } from "../availability/availabilityStore";
import type { MediaInput } from "../media/media";
import { mediaInput, mediaKey } from "../media/media";
import type { MediaSummary, TitleKind } from "../media/types";
import type { ProgressStore } from "../progress/progressStore";
import { api } from "../shared/api/http";
import { t } from "../shared/i18n";
import { queryString } from "../shared/routeQuery";
import type { Toast } from "../shared/toast";
import {
  useLatestRequest,
  type LatestRequest,
} from "../shared/useLatestRequest";
import { movieCredits, type MovieCredits } from "./mediaCredits";
import type { MediaDetail } from "./mediaDetail";
import type { TMDBNamedItem } from "./mediaMetadata";
import { initialOpenSeason } from "./seasonState";
import { useSeasons } from "./useSeasons";

const shownRecommendations = 12;
const noCredits: MovieCredits = { directors: [], cast: [] };

/** The title shown by a /movie, /tv or /collection route. */
export function createDetailStore(options: {
  route: RouteLocationNormalizedLoaded;
  availability: AvailabilityStore;
  progress: ProgressStore;
  toast: Toast;
}) {
  const { route, availability, progress, toast } = options;
  const kind = shallowRef<TitleKind>("movie");
  const detail = shallowRef<MediaDetail | null>(null);
  const keywords = shallowRef<TMDBNamedItem[]>([]);
  const credits = shallowRef<MovieCredits>(noCredits);
  const recommendations = shallowRef<MediaSummary[]>([]);
  const seasons = useSeasons(availability);
  const requests = useLatestRequest();

  const currentAvailability = computed(
    () =>
      detail.value &&
      availability.availability[mediaKey(kind.value, detail.value.id)],
  );
  const currentProgress = computed(
    () => detail.value && progress.progressFor(kind.value, detail.value.id),
  );
  /** The title and episodes on screen that are still being downloaded. */
  const downloads = computed((): MediaInput[] => {
    const downloading = (type: string, id: number) => {
      const known = availability.availability[mediaKey(type, id)];
      return known?.torrent && !known.available;
    };
    const { value: title } = detail;
    if (!title || kind.value === "collection") return [];
    return [
      ...(downloading(kind.value, title.id)
        ? [mediaInput(title, kind.value)]
        : []),
      ...seasons.allEpisodes.value
        .filter((episode) => downloading("episode", episode.id))
        .map((episode) => mediaInput(episode, "episode")),
    ];
  });

  function clear() {
    requests.invalidate();
    seasons.clear();
    detail.value = null;
  }

  /** Loads the route's title, then the rest of its page in the background. */
  async function load(refreshMetadata = false) {
    const latest = requests.begin();
    const [, routeKind, id] = route.path.split("/");
    const nextKind = routeKind as TitleKind;
    const path = `/catalog/${nextKind}/${id}`;
    const query = refreshMetadata ? "?refresh=true" : "";
    const optional = <T>(resource: string) =>
      api<T>(`${path}/${resource}`, { signal: latest.signal }).catch(
        () => null,
      );
    const keywordsRequest =
      nextKind === "collection"
        ? null
        : optional<{ keywords?: TMDBNamedItem[]; results?: TMDBNamedItem[] }>(
            `keywords${query}`,
          );
    const creditsRequest =
      nextKind === "movie" ? optional<object>(`credits${query}`) : null;

    const document = await api<MediaDetail>(`${path}${query}`, {
      signal: latest.signal,
    }).catch((reason) => {
      if (latest.isLatest()) throw reason;
      return null;
    });
    if (!document || !latest.isLatest()) return;

    kind.value = nextKind;
    keywords.value = [];
    credits.value = noCredits;
    recommendations.value = [];
    detail.value = { ...document, media_type: nextKind };
    seasons.open(
      detail.value,
      initialOpenSeason(
        document.id,
        progress.items.value,
        Number(queryString(route.query.season)),
      ),
    );
    void keywordsRequest?.then((result) => {
      if (latest.isLatest() && result)
        keywords.value = result.keywords || result.results || [];
    });
    void creditsRequest?.then((result) => {
      if (latest.isLatest() && result) credits.value = movieCredits(result);
    });
    if (nextKind !== "collection")
      void loadAvailabilityAndRecommendations(detail.value, nextKind, latest);
  }

  async function loadAvailabilityAndRecommendations(
    title: MediaDetail,
    titleKind: TitleKind,
    { isLatest, signal }: LatestRequest,
  ) {
    await availability.check([mediaInput(title, titleKind)]).catch(() => {});
    if (!isLatest()) return;
    const result = await api<{ results?: MediaSummary[] }>(
      `/catalog/${titleKind}/${title.id}/recommendations`,
      { signal },
    ).catch(() => null);
    if (!isLatest() || !result) return;
    recommendations.value = (result.results || [])
      .slice(0, shownRecommendations)
      .map((item) => ({ ...item, media_type: titleKind }));
    await availability.checkCards(recommendations.value);
  }

  async function refresh() {
    await load(true);
    toast.flash(t("refresh"));
  }

  return {
    clear,
    credits,
    currentAvailability,
    currentProgress,
    detail,
    downloads,
    keywords,
    kind,
    load,
    recommendations,
    refresh: toast.guard(refresh),
    seasons,
  };
}

export type DetailStore = ReturnType<typeof createDetailStore>;
export const detailKey: InjectionKey<DetailStore> = Symbol("detail");
