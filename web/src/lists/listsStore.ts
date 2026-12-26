import { computed, reactive, ref, type InjectionKey } from "vue";
import type { MediaSummary } from "../media/types";
import type { ProgressStore } from "../progress/progressStore";
import { api } from "../shared/api/http";
import { t } from "../shared/i18n";
import type { Toast } from "../shared/toast";
import { useLatestRequest } from "../shared/useLatestRequest";
import {
  canonicalListMediaType,
  mediaListItem,
  membershipKey,
  type ListMembership,
  type MediaList,
  type MediaListItem,
} from "./mediaLists";

const systemListNames = {
  favorites: "favorites",
  "watch-later": "watchLater",
  watched: "watched",
} as const;

export function listName(list: MediaList) {
  return list.systemKey ? t(systemListNames[list.systemKey]) : list.name;
}

const none: never[] = [];

export function createListsStore(options: {
  progress: ProgressStore;
  toast: Toast;
}) {
  const { progress, toast } = options;
  const lists = ref<MediaList[]>([]);
  const memberships = ref<ListMembership[]>([]);
  const mutations = reactive<Record<string, boolean>>({});
  const loads = useLatestRequest();

  const membershipIndex = computed(() => {
    const index = new Map<string, ListMembership[]>();
    for (const membership of memberships.value) {
      const key = membershipKey(membership.mediaType, membership.tmdbId);
      const known = index.get(key);
      if (known) known.push(membership);
      else index.set(key, [membership]);
    }
    return index;
  });
  const systemKeyIndex = computed(() => {
    const index = new Map<string, string[]>();
    for (const [key, entries] of membershipIndex.value)
      index.set(
        key,
        entries.flatMap(({ systemKey }) => systemKey || []),
      );
    return index;
  });

  async function load() {
    const { isLatest } = loads.begin();
    const [listsDocument, membershipsDocument] = await Promise.all([
      api<{ lists: MediaList[] | null }>("/lists"),
      api<{ items: ListMembership[] | null }>("/list-memberships"),
    ]);
    if (!isLatest()) return;
    lists.value = listsDocument.lists || [];
    memberships.value = membershipsDocument.items || [];
  }

  function membershipsFor(kind: string, id: number): ListMembership[] {
    return membershipIndex.value.get(membershipKey(kind, id)) || none;
  }

  /** The system lists a title is in, as MediaCard indicators. */
  function systemKeysFor(kind: string, id: number): string[] {
    return systemKeyIndex.value.get(membershipKey(kind, id)) || none;
  }

  function membershipIn(listId: number, kind: string, id: number) {
    return membershipsFor(kind, id).find((item) => item.listId === listId);
  }

  const mutationKey = (listId: number, kind: string, id: number) =>
    `${listId}:${membershipKey(kind, id)}`;

  /** The list a title is being added to or removed from right now, or 0. */
  function busyListFor(kind: string, id: number) {
    const busy = lists.value.find(
      (list) => mutations[mutationKey(list.id, kind, id)],
    );
    return busy?.id || 0;
  }

  /**
   * Adds the title to the list, or removes it when it is already there.
   * Memberships change as soon as the server agrees. One change runs at a
   * time per list and title, until everything it affects is loaded again.
   */
  async function toggle(
    list: MediaList,
    media: MediaSummary | MediaListItem,
    kind: string,
    options: {
      /** Keeps the date of a removal that is being undone. */
      addedAt?: string;
      /** Called as soon as the title is out of the list. */
      onRemoved?: (membership: ListMembership) => void;
    } = {},
  ) {
    const mediaType = canonicalListMediaType(kind);
    const item = mediaListItem(media, mediaType);
    if (options.addedAt) item.addedAt = options.addedAt;
    const key = mutationKey(list.id, mediaType, item.tmdbId);
    if (mutations[key]) return;
    const membership = membershipIn(list.id, mediaType, item.tmdbId);
    mutations[key] = true;
    try {
      if (membership) {
        await api(`/lists/${list.id}/items/${mediaType}/${item.tmdbId}`, {
          method: "DELETE",
        });
        memberships.value = memberships.value.filter(
          (candidate) =>
            candidate.listId !== list.id ||
            candidate.mediaType !== mediaType ||
            candidate.tmdbId !== item.tmdbId,
        );
        options.onRemoved?.(membership);
      } else {
        await api(`/lists/${list.id}/items`, {
          method: "POST",
          body: JSON.stringify(item),
        });
        addMembership(list, item);
      }
      await Promise.all([load(), progress.load()]);
      toast.flash(t(membership ? "removedFromList" : "addedToList"));
    } finally {
      delete mutations[key];
    }
  }

  async function toggleSystem(key: string, media: MediaSummary, kind: string) {
    const list = lists.value.find((item) => item.systemKey === key);
    if (list) await toggle(list, media, kind);
  }

  function addMembership(list: MediaList, item: MediaListItem) {
    if (membershipIn(list.id, item.mediaType, item.tmdbId)) return;
    memberships.value = [
      {
        listId: list.id,
        systemKey: list.systemKey,
        mediaType: item.mediaType,
        tmdbId: item.tmdbId,
        addedAt: item.addedAt || new Date().toISOString(),
      },
      ...memberships.value,
    ];
  }

  /** Records an item the server added by itself during a bulk import. */
  function recordImported(listId: number, item: MediaListItem) {
    const list = lists.value.find((candidate) => candidate.id === listId);
    if (!list) return;
    addMembership(list, item);
    list.itemCount += 1;
  }

  async function create(name: string) {
    await api("/lists", { method: "POST", body: JSON.stringify({ name }) });
    await load();
  }

  async function rename(id: number, name: string) {
    await api(`/lists/${id}`, {
      method: "PATCH",
      body: JSON.stringify({ name }),
    });
    await load();
  }

  async function remove(id: number) {
    await api(`/lists/${id}`, { method: "DELETE" });
    await load();
  }

  return {
    busyListFor,
    create,
    lists,
    load,
    membershipIn,
    recordImported,
    remove,
    rename,
    membershipsFor,
    systemKeysFor,
    toggle,
    toggleSystem,
  };
}

export type ListsStore = ReturnType<typeof createListsStore>;
export const listsKey: InjectionKey<ListsStore> = Symbol("lists");
