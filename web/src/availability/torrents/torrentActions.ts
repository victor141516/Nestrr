import { reactive, shallowRef, type InjectionKey } from "vue";
import { mediaInput, mediaKey } from "../../media/media";
import { api } from "../../shared/api/http";
import { errorMessage } from "../../shared/errorMessage";
import { t } from "../../shared/i18n";
import type { Toast } from "../../shared/toast";
import type { AvailabilityStore } from "../availabilityStore";
import type { TorrentMediaKind, TorrentSearchItem } from "./torrentDefaults";
import { waitForTorrentForceConfirmation } from "./torrentState";

export function createTorrentActions(options: {
  availability: AvailabilityStore;
  toast: Toast;
}) {
  const { availability, toast } = options;
  /** The title whose torrents are being searched, if any. */
  const search = shallowRef<{
    item: TorrentSearchItem;
    kind: TorrentMediaKind;
  } | null>(null);
  const forcing = reactive<Record<string, boolean>>({});

  async function refresh(item: TorrentSearchItem, kind: TorrentMediaKind) {
    const [next] = await availability.check([mediaInput(item, kind)]);
    return next?.torrent;
  }

  async function force(item: TorrentSearchItem, kind: TorrentMediaKind) {
    const key = mediaKey(kind, item.id);
    if (forcing[key]) return;
    forcing[key] = true;
    try {
      await api("/torrents/force-start", {
        method: "POST",
        body: JSON.stringify({ MediaType: kind, TMDBID: item.id }),
      });
      await waitForTorrentForceConfirmation(() => refresh(item, kind));
    } catch (reason) {
      toast.flash(`${t("forceStartFailed")}: ${errorMessage(reason)}`);
    } finally {
      forcing[key] = false;
    }
  }

  function openSearch(item: TorrentSearchItem, kind: TorrentMediaKind) {
    search.value = { item, kind };
  }

  function closeSearch() {
    search.value = null;
  }

  return {
    closeSearch,
    force,
    forcing,
    openSearch,
    refresh: toast.guard(refresh),
    search,
  };
}

export type TorrentActions = ReturnType<typeof createTorrentActions>;
export const torrentsKey: InjectionKey<TorrentActions> = Symbol("torrents");
