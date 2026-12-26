import {
  computed,
  ref,
  shallowRef,
  watch,
  type InjectionKey,
  type Ref,
} from "vue";
import type { RouteLocationNormalizedLoaded, Router } from "vue-router";
import type { AvailabilityStore } from "../availability/availabilityStore";
import { mediaKey, summaryKind } from "../media/media";
import type { CatalogMediaType } from "../media/mediaType";
import type { MediaSummary } from "../media/types";
import { session } from "../shared/api/session";
import { errorMessage } from "../shared/errorMessage";
import { throwIfAborted } from "../shared/mapLimit";
import {
  useLatestRequest,
  type LatestRequest,
} from "../shared/useLatestRequest";
import {
  exploreQuery,
  parseExploreQuery,
  type ExploreURLState,
} from "./discoverState";
import { createResultCache, resultCacheKey } from "./exploreCache";
import { minimumRatingVotes, sortMedia, type ExploreSort } from "./exploreSort";
import {
  fetchDiscovery,
  fetchDownloaded,
  fetchFiltered,
  fetchLocalRelationPreview,
  fetchLocalText,
  fetchRemoteText,
  type ExploreRequest,
  type ExploreResultSet,
} from "./exploreSources";
import { filterChips, withoutFilterGroup } from "./filterChips";
import { hydrateFilterNames } from "./hydrateFilterNames";
import {
  activeMovieFilterCount,
  cloneMovieFilters,
  createMovieFilters,
  filtersForKind,
  normalizeMovieFilters,
  type MovieFilters,
} from "./movieFilters";
import {
  productionCountryLabel,
  productionCountryOptions,
} from "./productionCountries";
import { useFilterOptions } from "./useFilterOptions";
import { useLiveSearchSchedule } from "./useLiveSearchSchedule";

const resultFadeMs = 100;

const userLanguage = () => session.user?.language || "en-US";

function deduplicate(media: MediaSummary[]) {
  const unique = new Map<string, MediaSummary>();
  for (const item of media) {
    const key = mediaKey(summaryKind(item), item.id);
    if (!unique.has(key)) unique.set(key, item);
  }
  return [...unique.values()];
}

/**
 * The search on the explore page. The URL is its state: actions navigate, and
 * every change of the query on "/" loads the results it describes. The route
 * loader starts the first search when the page is entered.
 */
export function createExploreStore(options: {
  router: Router;
  route: RouteLocationNormalizedLoaded;
  availability: AvailabilityStore;
  rottenTomatoesEnabled: Readonly<Ref<boolean>>;
}) {
  const { router, route, availability, rottenTomatoesEnabled } = options;
  const query = ref("");
  const searchType = ref<CatalogMediaType>("movie");
  const downloadedOnly = ref(false);
  const exploreSort = ref<ExploreSort>("popularity");
  const appliedMovieFilters = ref<MovieFilters | null>(null);
  const searchMode = ref<"idle" | "text" | "filters">("idle");

  const items = shallowRef<MediaSummary[]>([]);
  const searchPage = ref(1);
  const searchTotalPages = ref(0);
  const searchTotalResults = ref(0);
  const busy = ref(false);
  const loadingMore = ref(false);
  const error = ref("");
  const resultsTransitioning = shallowRef(false);

  const filterPanelOpen = ref(false);
  const movieFilterDraft = ref<MovieFilters>(createMovieFilters());
  const filterOptions = useFilterOptions();

  const requests = useLatestRequest();
  const cache = createResultCache();
  let liveRequest: LatestRequest | null = null;
  let localTextResult: {
    kind: CatalogMediaType;
    query: string;
    items: MediaSummary[];
  } | null = null;

  const searchStarted = computed(() => searchMode.value !== "idle");
  const movieFilterCount = computed(() =>
    activeMovieFilterCount(appliedMovieFilters.value),
  );
  const hasMoreSearchResults = computed(
    () => searchPage.value < searchTotalPages.value,
  );
  const canAutoLoad = computed(
    () =>
      hasMoreSearchResults.value &&
      !busy.value &&
      !loadingMore.value &&
      !error.value,
  );
  const countryNames = computed(
    () =>
      new Map(
        productionCountryOptions(filterOptions.countries.value).map(
          (option) => [option.value, productionCountryLabel(option)],
        ),
      ),
  );
  const appliedFilterChips = computed(() =>
    filterChips(appliedMovieFilters.value, {
      kind: searchType.value,
      rottenTomatoesEnabled: rottenTomatoesEnabled.value,
      genreName: (id) =>
        filterOptions.genres.value.find((genre) => genre.id === id)?.name ||
        String(id),
      countryName: (value) => countryNames.value.get(value) || value,
    }),
  );

  /** The state the results on screen were requested with. */
  function currentState(): ExploreURLState {
    return {
      kind: searchType.value,
      query: searchMode.value === "text" ? query.value.trim() : "",
      filters:
        searchMode.value === "filters" ? appliedMovieFilters.value : null,
      downloaded: downloadedOnly.value,
      sort: exploreSort.value,
    };
  }

  async function navigate(change: Partial<ExploreURLState> = {}) {
    const next = { ...currentState(), ...change };
    const target = {
      path: "/",
      query: exploreQuery(
        next.kind,
        next.query,
        next.filters,
        next.downloaded,
        next.sort,
      ),
    };
    if (router.resolve(target).fullPath === route.fullPath) await loadFromURL();
    else await router.push(target);
  }

  function commit(result: ExploreResultSet, added = result.items) {
    items.value = result.items;
    searchPage.value = result.page;
    searchTotalPages.value = result.totalPages;
    searchTotalResults.value = result.totalResults;
    if (result.downloaded) availability.markDownloaded(added);
    else void availability.checkCards(added);
  }

  function fadeResults() {
    if (!items.value.length) return Promise.resolve();
    resultsTransitioning.value = true;
    return new Promise<void>((resolve) => setTimeout(resolve, resultFadeMs));
  }

  /** TMDB's answer first, then what only the local catalog found. */
  function mergeLocalText(remote: ExploreResultSet, request: ExploreRequest) {
    if (
      localTextResult?.kind !== request.kind ||
      localTextResult.query !== request.query
    )
      return remote;
    const merged = deduplicate([...remote.items, ...localTextResult.items]);
    return {
      ...remote,
      items: merged,
      totalResults: Math.max(remote.totalResults, merged.length),
    };
  }

  async function fetchPage(
    request: ExploreRequest & Pick<ExploreURLState, "downloaded">,
  ): Promise<ExploreResultSet> {
    const { filters } = request;
    if (request.downloaded) {
      if (filters) await filterOptions.ensure(request.kind, request.language);
      return fetchDownloaded(request);
    }
    if (request.query) return fetchRemoteText(request);
    if (!filters) return fetchDiscovery(request);
    await filterOptions.ensure(request.kind, request.language);
    throwIfAborted(request.signal);
    return fetchFiltered({ ...request, filters });
  }

  function adoptState(state: ExploreURLState, { signal }: LatestRequest) {
    if (state.filters && !rottenTomatoesEnabled.value)
      state.filters = withoutFilterGroup(state.filters, "rottenTomatoes");
    if (!activeMovieFilterCount(state.filters)) state.filters = null;
    searchType.value = state.kind;
    liveSearch.syncQuery(state.query);
    downloadedOnly.value = state.downloaded;
    exploreSort.value = state.sort;
    searchMode.value = state.query
      ? "text"
      : state.filters
        ? "filters"
        : "idle";
    appliedMovieFilters.value = state.filters;
    movieFilterDraft.value = cloneMovieFilters(
      state.filters || createMovieFilters(),
    );
    if (state.filters)
      hydrateFilterNames(state.filters, signal, (rename) => {
        if (appliedMovieFilters.value)
          appliedMovieFilters.value = rename(appliedMovieFilters.value);
        movieFilterDraft.value = rename(movieFilterDraft.value);
      });
  }

  /** Never rejects: a failure is reported through `error`. */
  async function loadFromURL() {
    const latest = requests.begin();
    loadingMore.value = false;
    error.value = "";
    const state = parseExploreQuery(route.query);
    adoptState(state, latest);
    const language = userLanguage();
    // An open panel has to offer the genres of the media type on screen.
    if (filterPanelOpen.value)
      filterOptions.ensure(state.kind, language).catch((reason) => {
        if (latest.isLatest()) error.value = errorMessage(reason);
      });
    const key = resultCacheKey(state, language);
    // Text search is progressively enhanced: SQLite has already supplied a
    // usable collection. During TMDB reconciliation there must be no cache
    // commit, loading-state layout change, or transition commit before the
    // single final replacement.
    const keepsText = Boolean(state.query) && items.value.length > 0;
    const known = cache.get(key);
    // Revalidating only the first page would collapse the ones after it.
    const complete = known !== undefined && known.page > 1;
    const cached = complete || !keepsText ? known : undefined;
    if (cached) {
      commit(cached);
      resultsTransitioning.value = false;
      if (complete) {
        busy.value = false;
        return;
      }
    }
    const faded = cached || keepsText ? null : fadeResults();
    busy.value = !keepsText;
    const request = {
      ...state,
      language,
      page: 1,
      signal: latest.signal,
    };
    let answered = false;
    if (!cached && state.filters && !state.query && !state.downloaded)
      void fetchLocalRelationPreview({ ...request, filters: state.filters })
        .then((preview) => {
          if (answered || !latest.isLatest() || !preview?.items.length) return;
          commit(preview);
          resultsTransitioning.value = false;
        })
        .catch(() => {});
    try {
      const fetched = await fetchPage(request);
      answered = true;
      await faded;
      if (!latest.isLatest()) return;
      const fresh = state.downloaded
        ? fetched
        : mergeLocalText(fetched, request);
      const result = { ...fresh, items: deduplicate(fresh.items) };
      commit(result);
      cache.set(key, result);
    } catch (reason) {
      if (latest.isLatest()) error.value = errorMessage(reason);
    } finally {
      if (latest.isLatest()) {
        busy.value = false;
        resultsTransitioning.value = false;
      }
    }
  }

  async function loadMoreSearchResults() {
    if (!hasMoreSearchResults.value || busy.value || loadingMore.value) return;
    const latest = requests.begin();
    loadingMore.value = true;
    error.value = "";
    const state = currentState();
    const language = userLanguage();
    try {
      const next = await fetchPage({
        ...state,
        language,
        page: searchPage.value + 1,
        signal: latest.signal,
      });
      if (!latest.isLatest()) return;
      const all = deduplicate([...items.value, ...next.items]);
      const result = {
        ...next,
        items: state.query
          ? sortMedia(all, state.sort, minimumRatingVotes)
          : all,
      };
      commit(result, next.items);
      cache.set(resultCacheKey(state, language), result);
    } catch (reason) {
      if (latest.isLatest()) error.value = errorMessage(reason);
    } finally {
      if (latest.isLatest()) loadingMore.value = false;
    }
  }

  async function searchLocally(text: string) {
    if (downloadedOnly.value || !liveRequest) return;
    const { isLatest, signal } = liveRequest;
    const kind = searchType.value;
    try {
      const result = await fetchLocalText({ kind, query: text, signal });
      if (!isLatest()) return;
      localTextResult = { kind, query: text, items: result.items };
      appliedMovieFilters.value = null;
      searchMode.value = "text";
      commit(result);
      resultsTransitioning.value = false;
    } catch {
      // A transient local lookup must not erase the current collection or
      // prevent the final TMDB search from running.
    }
  }

  let settling: { key: string; done: Promise<void> } | null = null;
  /** Leaving the field and submitting it settle the same search only once. */
  async function settle(text: string) {
    const key = JSON.stringify([
      searchType.value,
      text,
      downloadedOnly.value,
      exploreSort.value,
    ]);
    if (settling?.key === key) return settling.done;
    const current = { key, done: navigate({ query: text, filters: null }) };
    settling = current;
    try {
      await current.done;
    } finally {
      if (settling === current) settling = null;
    }
  }

  const liveSearch = useLiveSearchSchedule({
    query,
    onInput: () => {
      liveRequest = requests.begin();
      loadingMore.value = false;
      busy.value = false;
      resultsTransitioning.value = false;
    },
    onLocal: searchLocally,
    onSettle: settle,
  });
  const settleSearch = () => liveSearch.settle();

  const retry = () =>
    searchMode.value === "filters" ? navigate() : settleSearch();

  async function toggleFilterPanel() {
    filterPanelOpen.value = !filterPanelOpen.value;
    if (!filterPanelOpen.value) return;
    movieFilterDraft.value = cloneMovieFilters(
      appliedMovieFilters.value || createMovieFilters(),
    );
    try {
      await filterOptions.ensure(searchType.value, userLanguage());
    } catch (reason) {
      error.value = errorMessage(reason);
    }
  }

  async function applyMovieFilters(filters: MovieFilters) {
    movieFilterDraft.value = normalizeMovieFilters(filters);
    await navigate({ query: "", filters: movieFilterDraft.value });
  }

  async function resetMovieFilters() {
    movieFilterDraft.value = createMovieFilters();
    await navigate({ query: "", filters: null });
  }

  async function removeMovieFilter(group: string) {
    if (!appliedMovieFilters.value) return;
    const filters = withoutFilterGroup(appliedMovieFilters.value, group);
    await navigate({
      query: "",
      filters: activeMovieFilterCount(filters) ? filters : null,
    });
  }

  async function selectSearchType(kind: CatalogMediaType) {
    const { filters } = currentState();
    await navigate({
      kind,
      filters: filters && filtersForKind(filters, kind, searchType.value),
    });
  }

  async function setDownloadedOnly(value: boolean) {
    if (downloadedOnly.value !== value) await navigate({ downloaded: value });
  }

  async function changeExploreSort(sort: ExploreSort) {
    await navigate({ sort });
  }

  watch(
    () => route.path === "/" && route.fullPath,
    (current, previous) => {
      // A search still being typed must not bring the user back here.
      if (!current) liveSearch.cancel();
      else if (previous) void loadFromURL();
    },
  );

  return {
    appliedFilterChips,
    applyMovieFilters,
    busy,
    canAutoLoad,
    changeExploreSort,
    downloadedOnly,
    error,
    exploreSort,
    filterOptionsLoading: filterOptions.loading,
    filterPanelOpen,
    hasMoreSearchResults,
    items,
    loadFromURL,
    loadMoreSearchResults,
    loadingMore,
    movieCountries: filterOptions.countries,
    movieFilterCount,
    movieFilterDraft,
    movieGenres: filterOptions.genres,
    query,
    removeMovieFilter,
    resetMovieFilters,
    resultsTransitioning,
    retry,
    searchStarted,
    searchTotalResults,
    searchType,
    selectSearchType,
    setDownloadedOnly,
    settleSearch,
    toggleFilterPanel,
  };
}

export type ExploreStore = ReturnType<typeof createExploreStore>;
export const exploreKey: InjectionKey<ExploreStore> = Symbol("explore");
