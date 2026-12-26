import {
  computed,
  onScopeDispose,
  reactive,
  ref,
  shallowRef,
  watch,
} from "vue";
import { useRoute, useRouter } from "vue-router";
import type { CatalogMediaType } from "../media/mediaType";
import { api } from "../shared/api/http";
import { errorMessage } from "../shared/errorMessage";
import { listIdFromPath } from "../shared/routes";
import type { Toast } from "../shared/toast";
import { useLatestRequest } from "../shared/useLatestRequest";
import type { ListsStore } from "./listsStore";
import {
  isCanonicalListViewQuery,
  listViewQuery,
  parseListViewQuery,
  type ListSort,
  type ListViewState,
} from "./listViewState";
import {
  membershipKey,
  type MediaList,
  type MediaListItem,
} from "./mediaLists";
import { sortListItems } from "./sortListItems";

const removalDelayMs = 2_000;

const itemKey = (item: MediaListItem) =>
  membershipKey(item.mediaType, item.tmdbId);

/** The list a /lists/:id page shows, or only its overview at /lists. */
export function useListPage(options: { lists: ListsStore; toast: Toast }) {
  const { lists, toast } = options;
  const route = useRoute();
  const router = useRouter();
  const listId = listIdFromPath(route.path);
  const requests = useLatestRequest();
  const loadedList = shallowRef<MediaList | null>(null);
  const items = ref<MediaListItem[]>([]);
  const error = shallowRef("");
  const view = computed(() => parseListViewQuery(route.query));
  // The store knows about renames and count changes made after the load.
  const list = computed(
    () =>
      loadedList.value &&
      (lists.lists.value.find((item) => item.id === listId) ||
        loadedList.value),
  );

  async function load() {
    if (!listId) return;
    if (!isCanonicalListViewQuery(route.query, view.value)) {
      // The query watcher loads the list once the URL is canonical.
      await router.replace({
        path: route.path,
        query: listViewQuery(route.query, view.value),
      });
      return;
    }
    const request = requests.begin();
    cancelRemovals();
    error.value = "";
    const params = new URLSearchParams({
      sort: view.value.sort,
      direction: view.value.direction,
      mediaType: view.value.mediaType,
    });
    try {
      const result = await api<{
        list: MediaList;
        items: MediaListItem[] | null;
      }>(`/lists/${listId}/items?${params}`, { signal: request.signal });
      if (!request.isLatest()) return;
      loadedList.value = result.list;
      items.value = result.items || [];
    } catch (reason) {
      if (request.isLatest()) error.value = errorMessage(reason);
    }
  }

  function updateView(patch: Partial<ListViewState>) {
    void router.push({
      path: route.path,
      query: listViewQuery(route.query, { ...view.value, ...patch }),
    });
  }
  const setMediaType = (mediaType: CatalogMediaType) =>
    updateView({ mediaType });
  const setSort = (sort: ListSort) => updateView({ sort });
  const toggleDirection = () =>
    updateView({ direction: view.value.direction === "desc" ? "asc" : "desc" });

  // A removed row lingers so that the removal can be undone in place.
  const removals = reactive(
    new Map<string, { addedAt: string; timer: number }>(),
  );

  function dropRow(item: MediaListItem) {
    const key = itemKey(item);
    items.value = items.value.filter((candidate) => itemKey(candidate) !== key);
  }

  function cancelRemoval(key: string) {
    window.clearTimeout(removals.get(key)?.timer);
    removals.delete(key);
  }

  function cancelRemovals() {
    for (const key of [...removals.keys()]) cancelRemoval(key);
  }

  function scheduleRemoval(item: MediaListItem, addedAt: string) {
    const key = itemKey(item);
    removals.set(key, {
      addedAt,
      timer: window.setTimeout(() => {
        removals.delete(key);
        dropRow(item);
      }, removalDelayMs),
    });
  }

  const isPendingRemoval = (item: MediaListItem) => removals.has(itemKey(item));

  async function toggle(target: MediaList, item: MediaListItem) {
    const { mediaType, tmdbId } = item;
    if (target.id !== listId) return lists.toggle(target, item, mediaType);
    if (lists.busyListFor(mediaType, tmdbId) === listId) return;
    const pending = removals.get(itemKey(item));
    const membership = lists.membershipIn(listId, mediaType, tmdbId);
    cancelRemoval(itemKey(item));
    try {
      await lists.toggle(target, item, mediaType, pending?.addedAt);
    } finally {
      if (!lists.membershipIn(listId, mediaType, tmdbId)) {
        if (membership)
          scheduleRemoval(item, membership.addedAt || item.addedAt || "");
        else if (pending) dropRow(item);
      }
    }
  }

  function acceptImported(item: MediaListItem, added: boolean) {
    if (view.value.mediaType === item.mediaType) {
      const key = itemKey(item);
      const next = [...items.value];
      const known = next.findIndex((candidate) => itemKey(candidate) === key);
      if (known >= 0) next[known] = item;
      else next.push(item);
      items.value = sortListItems(next, view.value.sort, view.value.direction);
    }
    if (added) lists.recordImported(listId, item);
  }

  watch(
    [
      () => route.path,
      () => route.query.type,
      () => route.query.sort,
      () => route.query.direction,
    ],
    ([path], [previousPath]) => {
      if (path === previousPath) void load();
    },
  );
  onScopeDispose(cancelRemovals);
  void load();

  return {
    acceptImported,
    error,
    isPendingRemoval,
    items,
    list,
    listId,
    load,
    setMediaType,
    setSort,
    toggle: toast.guard(toggle),
    toggleDirection,
    view,
  };
}
