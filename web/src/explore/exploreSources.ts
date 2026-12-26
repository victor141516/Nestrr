import type { CatalogMediaType } from "../media/mediaType";
import type { MediaSummary } from "../media/types";
import { api } from "../shared/api/http";
import { mapLimit, throwIfAborted } from "../shared/mapLimit";
import { usAgeFromDetails, type RatedDetails } from "./ageRatings";
import { discoverParams } from "./discoverParams";
import {
  downloadedFiltersNeedDetails,
  downloadedMediaFromLibrary,
  matchesDownloadedMedia,
  type DownloadedExploreMedia,
  type DownloadedLibraryItem,
} from "./downloadedExplore";
import {
  discoverSortBy,
  minimumRatingVotes,
  sortMedia,
  type ExploreSort,
} from "./exploreSort";
import {
  matchesAge,
  matchesRottenTomatoes,
  type FilterOption,
  type MovieFilters,
} from "./movieFilters";

export type ExploreRequest = {
  kind: CatalogMediaType;
  query: string;
  sort: ExploreSort;
  filters: MovieFilters | null;
  language: string;
  page: number;
  signal: AbortSignal;
};

export type ExploreResultSet = {
  items: MediaSummary[];
  page: number;
  totalPages: number;
  totalResults: number;
  /** The titles come from the library, so their availability is known. */
  downloaded?: boolean;
};

type ResultPage<T = MediaSummary> = {
  results?: T[];
  page?: number;
  total_pages?: number;
  total_results?: number;
};

/** How many per-title requests a single search may have in flight. */
const detailRequests = 6;

function resultSet(
  response: ResultPage,
  request: ExploreRequest,
  items: MediaSummary[],
): ExploreResultSet {
  return {
    items,
    page: Number(response.page) || request.page,
    totalPages: Number(response.total_pages) || 1,
    totalResults: Number(response.total_results) || items.length,
  };
}

const singlePage = (items: MediaSummary[]): ExploreResultSet => ({
  items,
  page: 1,
  totalPages: 1,
  totalResults: items.length,
});

const typed = <T extends MediaSummary>(
  response: ResultPage<T>,
  kind: CatalogMediaType,
) => (response.results || []).map((item) => ({ ...item, media_type: kind }));

const idList = (options: FilterOption[]) =>
  options.map((option) => option.id).join(",");

/** Everything TMDB knows, in the requested order. */
export async function fetchDiscovery(
  request: ExploreRequest,
): Promise<ExploreResultSet> {
  const { kind, sort, signal } = request;
  const params = new URLSearchParams({
    language: request.language,
    page: String(request.page),
    sort_by: discoverSortBy(sort, kind),
  });
  if (sort === "rating") params.set("vote_count.gte", `${minimumRatingVotes}`);
  const response = await api<ResultPage>(
    `/catalog/discover/${kind}?${params}`,
    { signal },
  );
  return resultSet(response, request, typed(response, kind));
}

/** TMDB's text search, which cannot sort: each page is sorted here. */
export async function fetchRemoteText(
  request: ExploreRequest,
): Promise<ExploreResultSet> {
  const { kind, query, language, page, signal } = request;
  const response = await api<ResultPage>(
    `/catalog/search/${kind}?query=${encodeURIComponent(query)}&language=${language}&page=${page}`,
    { signal },
  );
  const items = sortMedia(
    typed(response, kind),
    request.sort,
    minimumRatingVotes,
  );
  return resultSet(response, request, items);
}

/** The server's own catalog, fast enough to follow typing. */
export async function fetchLocalText(
  request: Pick<ExploreRequest, "kind" | "query" | "signal">,
): Promise<ExploreResultSet> {
  const { kind, query, signal } = request;
  const response = await api<ResultPage>(
    `/catalog/local/search/${kind}?query=${encodeURIComponent(query)}&limit=40`,
    { signal },
  );
  const items = typed(response, kind);
  return {
    ...singlePage(items),
    totalResults: Number(response.total_results) || items.length,
  };
}

/** Advanced filters. TMDB cannot filter by age or Rotten Tomatoes score. */
export async function fetchFiltered(
  request: ExploreRequest & { filters: MovieFilters },
): Promise<ExploreResultSet> {
  const { filters, kind, sort, signal } = request;
  const params = discoverParams(
    filters,
    request.language,
    request.page,
    kind,
    discoverSortBy(sort, kind),
  );
  if (sort === "rating") params.set("vote_count.gte", `${minimumRatingVotes}`);
  const endpoint =
    kind === "movie" && filters.directors.length
      ? "/people/discover/movie"
      : `/catalog/discover/${kind}`;
  const response = await api<ResultPage>(`${endpoint}?${params}`, { signal });
  const items = await filterByAge(typed(response, kind), filters, kind, signal);
  return resultSet(
    response,
    request,
    items.filter((item) =>
      matchesRottenTomatoes(item.rotten_tomatoes_score, filters),
    ),
  );
}

const ratingsResource = (kind: CatalogMediaType) =>
  kind === "movie" ? "release_dates" : "content_ratings";

async function filterByAge(
  items: MediaSummary[],
  filters: MovieFilters,
  kind: CatalogMediaType,
  signal: AbortSignal,
) {
  if (filters.ageMin === null && filters.ageMax === null) return items;
  const matches = await mapLimit(
    items,
    detailRequests,
    async (item) => {
      try {
        const details = await api<RatedDetails>(
          `/catalog/${kind}/${item.id}?append_to_response=${ratingsResource(kind)}`,
          { signal },
        );
        return matchesAge(usAgeFromDetails(details, kind), filters);
      } catch {
        return true;
      }
    },
    signal,
  );
  return items.filter((_, index) => matches[index]);
}

function localPeopleMedia(filters: MovieFilters, signal: AbortSignal) {
  const params = new URLSearchParams();
  if (filters.cast.length) params.set("cast", idList(filters.cast));
  if (filters.directors.length)
    params.set("directors", idList(filters.directors));
  return api<ResultPage<DownloadedExploreMedia>>(
    `/people/local-media?${params}`,
    { signal },
  );
}

/** The files on disk, filtered and sorted here from their metadata. */
export async function fetchDownloaded(
  request: ExploreRequest,
): Promise<ExploreResultSet> {
  const { filters, kind, signal } = request;
  const library = await api<{ items?: DownloadedLibraryItem[] }>("/library", {
    signal,
  });
  throwIfAborted(signal);
  let items = downloadedMediaFromLibrary(library.items || [], kind);
  if (kind === "movie" && (filters?.cast.length || filters?.directors.length)) {
    const local = await localPeopleMedia(filters, signal);
    throwIfAborted(signal);
    const matching = new Set((local.results || []).map((item) => item.id));
    items = items.filter((item) => matching.has(item.id));
  }
  if (filters && downloadedFiltersNeedDetails(filters))
    items = await withDetails(items, filters, request);
  return {
    ...singlePage(
      sortMedia(
        items.filter((item) =>
          matchesDownloadedMedia(item, request.query, filters),
        ),
        request.sort,
      ),
    ),
    downloaded: true,
  };
}

function withDetails(
  items: DownloadedExploreMedia[],
  filters: MovieFilters,
  { kind, language, signal }: ExploreRequest,
) {
  const resources = [ratingsResource(kind)];
  if (filters.includeKeywords.length || filters.excludeKeywords.length)
    resources.push("keywords");
  return mapLimit(
    items,
    detailRequests,
    async (media): Promise<DownloadedExploreMedia> => {
      try {
        const details = await api<DownloadedExploreMedia & RatedDetails>(
          `/catalog/${kind}/${media.id}?append_to_response=${resources}&language=${language}`,
          { signal },
        );
        return {
          ...media,
          ...details,
          id: media.id,
          media_type: kind,
          _ageRating: usAgeFromDetails(details, kind),
        };
      } catch {
        return media;
      }
    },
    signal,
  );
}

/**
 * What the server already knows about the selected people and companies, to be
 * shown while TMDB answers. Null when the filters name neither.
 */
export async function fetchLocalRelationPreview(
  request: ExploreRequest & { filters: MovieFilters },
): Promise<ExploreResultSet | null> {
  const { filters, kind, signal } = request;
  if (kind !== "movie") return null;
  const requests: Promise<ResultPage<DownloadedExploreMedia>>[] = [];
  if (filters.cast.length || filters.directors.length)
    requests.push(localPeopleMedia(filters, signal));
  if (filters.includeCompanies.length)
    requests.push(
      api(
        `/companies/local-media?${new URLSearchParams({
          companies: idList(filters.includeCompanies),
        })}`,
        { signal },
      ),
    );
  if (!requests.length) return null;
  const [first = [], ...others] = (await Promise.all(requests)).map(
    (response) => typed(response, kind),
  );
  const otherIDs = others.map((group) => new Set(group.map(({ id }) => id)));
  return singlePage(
    sortMedia(
      first.filter(
        (item) =>
          otherIDs.every((ids) => ids.has(item.id)) &&
          matchesDownloadedMedia(item, "", filters),
      ),
      request.sort,
    ),
  );
}
