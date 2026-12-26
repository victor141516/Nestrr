import { shallowRef, watch } from "vue";
import type { RouteLocationNormalizedLoaded, Router } from "vue-router";
import type { AvailabilityStore } from "../availability/availabilityStore";
import type { DetailStore } from "../detail/detailStore";
import type { ExploreStore } from "../explore/exploreStore";
import type { ListsStore } from "../lists/listsStore";
import { withoutPlayback } from "../playback/playbackRoute";
import type { ContinueWatchingStore } from "../progress/continueWatchingStore";
import type { ProgressStore } from "../progress/progressStore";
import { errorMessage } from "../shared/errorMessage";
import type { RouteQuery } from "../shared/routeQuery";
import { isDetailPath, listIdFromPath } from "../shared/routes";
import { useLatestRequest } from "../shared/useLatestRequest";

/** The part of a query that needs the whole page to be loaded again. */
export function routeLoadQuery(path: string, query: RouteQuery): RouteQuery {
  // Explore follows its own query.
  if (path === "/") return {};
  const next = withoutPlayback(query);
  if (path.startsWith("/tv/")) {
    delete next.season;
    delete next.episode;
  }
  if (path === "/recommendations") delete next.type;
  if (listIdFromPath(path)) {
    delete next.type;
    delete next.sort;
    delete next.direction;
  }
  return next;
}

/**
 * Loads what every page shares when a page is entered, and what the explore
 * and detail pages show. The other pages load themselves once mounted.
 */
export function useRouteLoader(options: {
  router: Router;
  route: RouteLocationNormalizedLoaded;
  availability: AvailabilityStore;
  progress: ProgressStore;
  lists: ListsStore;
  continueWatching: ContinueWatchingStore;
  explore: ExploreStore;
  detail: DetailStore;
}) {
  const { router, route, availability, progress, lists, detail } = options;
  const requests = useLatestRequest();
  // The first load starts once the shell is mounted; no page mounts before it.
  const loading = shallowRef(route.path !== "/");
  const error = shallowRef("");

  /** Never rejects: a failure is reported through `error`. */
  async function load() {
    const { isLatest } = requests.begin();
    const { path } = route;
    error.value = "";
    detail.clear();
    loading.value = path !== "/";
    try {
      const status = availability.loadStatus();
      const shared = Promise.all([lists.load(), progress.load()]);
      if (isDetailPath(path)) {
        // The page is useful before the integrations answer.
        status.catch(() => {});
        await shared;
        if (isLatest()) await detail.load();
      } else if (path === "/")
        await Promise.all([
          status,
          options.explore.loadFromURL(),
          shared.then(() =>
            isLatest() ? options.continueWatching.load() : undefined,
          ),
        ]);
      else await Promise.all([status, shared]);
    } catch (reason) {
      if (isLatest()) error.value = errorMessage(reason);
    } finally {
      if (isLatest()) loading.value = false;
    }
  }

  watch(
    () =>
      router.resolve({
        path: route.path,
        query: routeLoadQuery(route.path, route.query),
      }).fullPath,
    () => void load(),
  );

  return { error, load, loading };
}
