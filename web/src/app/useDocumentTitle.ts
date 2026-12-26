import { computed, onScopeDispose, watch, type Ref } from "vue";
import type { RouteLocationNormalizedLoaded } from "vue-router";
import type { DetailStore } from "../detail/detailStore";
import { listName, type ListsStore } from "../lists/listsStore";
import { mediaTitle } from "../media/media";
import type { Player } from "../playback/playbackHost";
import type { Playable } from "../playback/playbackRoute";
import { episodeCode } from "../shared/format";
import { t, type TranslationKey } from "../shared/i18n";
import { listIdFromPath } from "../shared/routes";

const applicationName = "Nestrr";

const pageNames: Record<string, TranslationKey> = {
  "/": "explore",
  "/lists": "lists",
  "/recommendations": "recommendations",
  "/settings": "settings",
  "/admin": "admin",
};

function playableTitle({ kind, item }: Playable) {
  const title = mediaTitle(item);
  if (kind === "movie") return title;
  return [
    item.show || title,
    episodeCode(item),
    title === item.show ? "" : title,
  ]
    .filter(Boolean)
    .join(" · ");
}

/** Names the browser tab after what is playing, or else after the page. */
export function useDocumentTitle(options: {
  route: RouteLocationNormalizedLoaded;
  player: Readonly<Ref<Player | null>>;
  detail: DetailStore;
  lists: ListsStore;
}) {
  const { route, player, detail, lists } = options;

  function pageTitle() {
    const listId = listIdFromPath(route.path);
    if (listId) {
      const list = lists.lists.value.find((item) => item.id === listId);
      return list ? listName(list) : t("lists");
    }
    const page = pageNames[route.path];
    if (page) return t(page);
    if (detail.detail.value) return mediaTitle(detail.detail.value);
    // The last route of the router matches every unknown path.
    return route.matched[0]?.path === "/:pathMatch(.*)*"
      ? t("pageNotFound")
      : "";
  }

  const title = computed(() => {
    const name = player.value ? playableTitle(player.value) : pageTitle();
    return name ? `${name} · ${applicationName}` : applicationName;
  });
  watch(title, (value) => (document.title = value), { immediate: true });
  onScopeDispose(() => (document.title = applicationName));
}
