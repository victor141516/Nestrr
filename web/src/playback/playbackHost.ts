import { computed, shallowRef, watch, type InjectionKey, type Ref } from "vue";
import type { RouteLocationNormalizedLoaded, Router } from "vue-router";
import type {
  Availability,
  AvailabilityStore,
} from "../availability/availabilityStore";
import type { ListsStore } from "../lists/listsStore";
import { mediaInput, mediaKey, mediaTitle } from "../media/media";
import type { Episode, MediaSummary } from "../media/types";
import type { Progress, ProgressStore } from "../progress/progressStore";
import { api } from "../shared/api/http";
import { session } from "../shared/api/session";
import { errorMessage } from "../shared/errorMessage";
import { t } from "../shared/i18n";
import { queryString } from "../shared/routeQuery";
import type { Toast } from "../shared/toast";
import { useLatestRequest } from "../shared/useLatestRequest";
import { episodeNavigationCapabilities } from "./episodeNavigation";
import { preferredAudioLanguage } from "./mediaPreferences";
import { advanceGate, createGate } from "./playbackGate";
import { playbackPlayerURL } from "./playbackPlayerURL";
import {
  playbackQuery,
  playbackRequested,
  withoutPlayback,
  type Playable,
} from "./playbackRoute";
import type { PlarrEvent } from "./playerProtocol";
import { useAutoplayCountdown } from "./useAutoplayCountdown";
import { createRoom, recallRoom, rememberRoom } from "./watchParty";

export type Player = Playable & {
  url: string;
  origin: string;
  /** Set while playing in a watch party. */
  roomId: string;
  /** How many times an expired authorization was renewed. */
  renewals: number;
};

/** What the page on screen has to play. */
export type PlaybackCatalog = {
  movie: Readonly<Ref<MediaSummary | null>>;
  seasons: Readonly<
    Ref<
      readonly {
        season: { season_number: number; episode_count?: number };
        episodes: readonly Episode[];
      }[]
    >
  >;
};

type Grant = {
  playerUrl: string;
  originalDownloadUrl: string;
  playbackToken?: string;
};

type EpisodeNavigation =
  | { endOfSeries: true }
  | {
      endOfSeries?: false;
      item: Omit<Episode, "show" | "showId">;
      showId: number;
      showName: string;
      availability?: Pick<Availability, "available">;
    };

const playableKey = ({ kind, item }: Playable) => mediaKey(kind, item.id);

export function createPlaybackHost(options: {
  router: Router;
  route: RouteLocationNormalizedLoaded;
  catalog: PlaybackCatalog;
  availability: AvailabilityStore;
  progress: ProgressStore;
  lists: ListsStore;
  toast: Toast;
}) {
  const { router, route, catalog, progress, lists, toast } = options;
  const { availability } = options.availability;
  const player = shallowRef<Player | null>(null);
  const openings = useLatestRequest();
  let openingKey = "";
  let gate = createGate(false);
  const {
    countdown: autoplay,
    schedule: scheduleAutoplay,
    cancel: cancelAutoplay,
  } = useAutoplayCountdown();

  const requestGrant = (playable: Playable, signal?: AbortSignal) =>
    api<Grant>("/playback/grant", {
      method: "POST",
      body: JSON.stringify(mediaInput(playable.item, playable.kind)),
      signal,
    });

  function playerContext({ kind, item }: Playable, known?: Progress) {
    const params = new URLSearchParams();
    const audio = preferredAudioLanguage(
      known?.audioLanguage,
      session.user?.language,
    );
    if (audio) params.set("audio", audio);
    if (known?.subtitleLanguage)
      params.set("subtitles", known.subtitleLanguage);
    if (known?.subtitlesEnabled) params.set("subtitlesEnabled", "true");
    params.set("contentId", mediaKey(kind, item.id));
    if (kind === "episode") {
      params.set("season", String(item.season_number));
      params.set("episode", String(item.episode_number));
      const { hasNext, hasPrevious } = episodeNavigationCapabilities(
        catalog.seasons.value,
        item,
      );
      params.set("hasPrevious", hasPrevious ? "1" : "0");
      params.set("hasNext", hasNext ? "1" : "0");
    }
    const title = (kind === "episode" && item.show) || mediaTitle(item);
    if (title) params.set("title", title);
    params.set("parentOrigin", location.origin);
    return params;
  }

  function show(
    playable: Playable,
    playerUrl: string,
    extra: {
      params?: Record<string, string>;
      roomId?: string;
      renewals?: number;
    },
  ) {
    cancelAutoplay();
    const known = progress.progressFor(playable.kind, playable.item.id);
    const params = playerContext(playable, known);
    for (const [name, value] of Object.entries(extra.params || {}))
      params.set(name, value);
    player.value = {
      ...playable,
      url: playbackPlayerURL(playerUrl, params),
      origin: new URL(playerUrl).origin,
      roomId: extra.roomId || "",
      renewals: extra.renewals || 0,
    };
    gate = createGate(Boolean(known?.started));
  }

  /** Asks for a grant and shows the player; false when it did not open. */
  async function open(
    playable: Playable,
    renewal: { startSeconds?: number; renewals?: number } = {},
  ): Promise<boolean> {
    const key = `${playableKey(playable)}:${renewal.renewals || 0}`;
    if (openingKey === key) return false;
    const { isLatest, signal } = openings.begin();
    openingKey = key;
    try {
      const grant = await requestGrant(playable, signal);
      if (!isLatest()) return false;
      const start =
        renewal.startSeconds ??
        progress.progressFor(playable.kind, playable.item.id)?.resumeSeconds;
      show(playable, grant.playerUrl, {
        params: {
          ...(start ? { start: String(start) } : {}),
          ...(grant.playbackToken
            ? { playbackToken: grant.playbackToken }
            : {}),
        },
        renewals: renewal.renewals,
      });
      return true;
    } catch (reason) {
      if (isLatest()) toast.flash(errorMessage(reason, "playbackUnavailable"));
      return false;
    } finally {
      if (isLatest()) openingKey = "";
    }
  }

  function playerRoute(playable: Playable, room?: string) {
    const query = playbackQuery(route.query, playable);
    return {
      path:
        playable.kind === "episode"
          ? `/tv/${playable.item.showId}`
          : route.path,
      query: room ? { ...query, room } : query,
    };
  }

  async function play(playable: Playable) {
    if (!(await open(playable))) return;
    const target = playerRoute(playable);
    if (wantsPlayback.value) await router.replace(target);
    else await router.push(target);
  }

  async function createWatchParty(playable: Playable) {
    const { isLatest } = openings.begin();
    openingKey = "";
    const room = await createRoom(mediaInput(playable.item, playable.kind));
    if (!isLatest()) return;
    rememberRoom(room);
    show(playable, room.playerUrl, { roomId: room.roomId });
    await router.push(playerRoute(playable, room.roomId));
  }

  /** Forgets a player that has been asked for but is not open yet. */
  function cancelOpening() {
    openings.invalidate();
    openingKey = "";
  }

  /** Takes the player away without touching the route. */
  function dismiss() {
    cancelOpening();
    cancelAutoplay();
    player.value = null;
  }

  function close() {
    dismiss();
    if (!wantsPlayback.value) return;
    const target = { path: route.path, query: withoutPlayback(route.query) };
    if (window.history.state?.back === router.resolve(target).fullPath)
      router.back();
    else void router.replace(target);
  }

  async function download(playable: Playable, quality = "original") {
    try {
      const grant = await requestGrant(playable);
      const link = document.createElement("a");
      link.href = grant.originalDownloadUrl.replace(
        "/download/original",
        `/download/${quality}`,
      );
      link.rel = "noreferrer";
      document.body.appendChild(link);
      link.click();
      link.remove();
    } catch (reason) {
      toast.flash(errorMessage(reason, "downloadUnavailable"));
    }
  }

  async function navigateEpisode(direction: "next" | "previous") {
    const current = player.value;
    if (current?.kind !== "episode") return;
    const { item } = current;
    try {
      const result = await api<EpisodeNavigation>("/playback/navigation", {
        method: "POST",
        body: JSON.stringify({
          direction,
          showId: item.showId,
          showName: item.show,
          season: item.season_number,
          episode: item.episode_number,
        }),
      });
      // Closed, or already on another episode: this answer no longer applies.
      if (player.value !== current) return;
      if (result.endOfSeries) {
        close();
        toast.flash(t("endOfSeries"));
        return;
      }
      const { showId, showName } = result;
      const next: Episode = { ...result.item, showId, show: showName };
      if (result.availability?.available) {
        await play({ kind: "episode", item: next });
        return;
      }
      dismiss();
      toast.flash(t("unavailable"));
      await router.push(
        `/tv/${showId}?season=${next.season_number}&episode=${next.episode_number}`,
      );
    } catch (reason) {
      if (player.value === current)
        toast.flash(errorMessage(reason, "playbackUnavailable"));
    }
  }

  function playNext() {
    cancelAutoplay();
    void navigateEpisode("next");
  }

  async function renewAuthorization(current: Player, startSeconds: number) {
    const renewals = current.renewals + 1;
    if (renewals === 1) {
      if (!current.roomId) {
        await open(current, { startSeconds, renewals });
        return;
      }
      // Never leave the room for a solo player: open the same room again.
      const roomUrl = recallRoom(current.roomId);
      if (roomUrl) {
        show(current, roomUrl, { roomId: current.roomId, renewals });
        return;
      }
    }
    toast.flash(t("playbackAuthorizationExpired"));
  }

  async function saveEvent(
    event: PlarrEvent,
    { kind, item }: Playable,
    qualified: boolean,
  ): Promise<Progress | null> {
    const episode = kind === "episode" ? item : null;
    const saved = await api<Partial<Progress>>("/playback/events", {
      method: "POST",
      body: JSON.stringify({
        ...event,
        mediaType: kind,
        tmdbId: item.id,
        showTmdbId: episode?.showId ?? 0,
        seasonNumber: episode?.season_number ?? 0,
        episodeNumber: episode?.episode_number ?? 0,
        qualified,
      }),
    }).catch(() => null);
    // A repeated event is acknowledged without a progress row.
    return saved?.tmdbId ? (saved as Progress) : null;
  }

  async function onPlayerEvent(event: PlarrEvent) {
    const current = player.value;
    if (!current) return;
    if (event.type === "authorization-expired") {
      await renewAuthorization(current, event.positionSeconds);
      return;
    }
    gate = advanceGate(gate, event, performance.now());
    const { qualified } = gate;
    if (event.type === "closed") close();

    const saved = await saveEvent(event, current, qualified);
    // The server's answer is recorded even when the player has moved on.
    if (saved) {
      const known = progress.progressFor(current.kind, current.item.id);
      progress.upsert(saved);
      // Finishing a title moves it between the system lists.
      if (saved.watched && !known?.watched) await lists.load().catch(() => {});
    }
    if (player.value !== current) return;
    if (saved) gate = { ...gate, hadProgress: saved.started };
    if (event.type === "next-requested") void navigateEpisode("next");
    if (event.type === "previous-requested") void navigateEpisode("previous");
    if (event.type === "ended" && saved?.watched) {
      toast.flash(t("watched"));
      if (current.kind === "episode" && !gate.playing)
        scheduleAutoplay(() => void navigateEpisode("next"));
    }
  }

  const wantsPlayback = computed(() => playbackRequested(route.query));
  /** The title the URL asks to play, once it is known to be playable. */
  const requested = computed((): (Playable & { roomId: string }) | null => {
    if (!wantsPlayback.value) return null;
    const playable = requestedMovie() || requestedEpisode();
    if (!playable) return null;
    const roomId = queryString(route.query.room);
    if (!roomId && !availability[playableKey(playable)]?.playerUrl) return null;
    return { ...playable, roomId };
  });

  function requestedMovie(): Playable | null {
    const item = catalog.movie.value;
    // The catalog still holds the previous title while a page is entered.
    if (!item || route.path !== `/movie/${item.id}`) return null;
    return { kind: "movie", item };
  }

  function requestedEpisode(): Playable | null {
    const season = Number(queryString(route.query.season));
    const number = Number(queryString(route.query.episode));
    const item = catalog.seasons.value
      .find((view) => view.season.season_number === season)
      ?.episodes.find((episode) => episode.episode_number === number);
    if (!item || route.path !== `/tv/${item.showId}`) return null;
    return { kind: "episode", item };
  }

  function restore() {
    const target = requested.value;
    if (!target) return;
    const current = player.value;
    if (
      current &&
      playableKey(current) === playableKey(target) &&
      current.roomId === target.roomId
    )
      return;
    if (!target.roomId) {
      void open(target);
      return;
    }
    const roomUrl = recallRoom(target.roomId);
    if (roomUrl) show(target, roomUrl, { roomId: target.roomId });
    else {
      toast.flash(t("unavailable"));
      close();
    }
  }

  watch(
    () =>
      requested.value &&
      `${playableKey(requested.value)}:${requested.value.roomId}`,
    restore,
  );
  // It was asked for on the page that is being left.
  watch(() => route.path, cancelOpening);
  watch(wantsPlayback, (wanted) => {
    if (!wanted) dismiss();
  });

  return {
    autoplay,
    cancelAutoplay,
    close,
    createWatchParty,
    download,
    onPlayerEvent,
    play,
    player,
    playNext,
  };
}

export type PlaybackHost = ReturnType<typeof createPlaybackHost>;
export const playbackKey: InjectionKey<PlaybackHost> = Symbol("playback");
