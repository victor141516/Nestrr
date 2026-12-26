import { reactive, type InjectionKey } from "vue";
import { api } from "../shared/api/http";
import { streamAvailability } from "../shared/api/streams";
import { mediaInput, mediaKey, type MediaInput } from "../media/media";
import type { Episode, MediaSummary } from "../media/types";
import type { TorrentDownload } from "./torrents/torrentState";

export type AvailabilityState = "complete" | "partial" | "none" | "downloading";

type AvailabilityReply = {
  kind: MediaInput["kind"];
  tmdbId: number;
  available: boolean;
  playerUrl?: string;
  originalDownloadUrl?: string;
  torrent?: TorrentDownload;
};

export type Availability = AvailabilityReply & { state: AvailabilityState };

export type Integration = {
  configured: boolean;
  healthy: boolean;
  message?: string;
};

const itemsPerCheck = 200;

/** A show is available as soon as one episode is, so it is never "complete". */
function availabilityState(item: AvailabilityReply): AvailabilityState {
  if (item.available) return item.kind === "show" ? "partial" : "complete";
  return item.torrent ? "downloading" : "none";
}

export function createAvailabilityStore() {
  const availability = reactive<Record<string, Availability>>({});
  const integrations = reactive<Record<string, Integration>>({});
  const categories = reactive({ movie: "Movies", show: "Shows" });

  async function loadStatus() {
    const status = await api<{
      integrations: Record<string, Integration>;
      categories: { movie: string; show: string };
    }>("/integrations/status");
    Object.assign(integrations, status.integrations);
    Object.assign(categories, status.categories);
  }

  function record(item: AvailabilityReply): Availability {
    const key = mediaKey(item.kind === "show" ? "tv" : item.kind, item.tmdbId);
    const next = { ...item, state: availabilityState(item) };
    availability[key] = next;
    return next;
  }

  /** Checks now and records the answers. */
  async function check(inputs: MediaInput[]): Promise<Availability[]> {
    const checked: Availability[] = [];
    for (let start = 0; start < inputs.length; start += itemsPerCheck) {
      const reply = await api<{ items: AvailabilityReply[] }>(
        "/availability/check",
        {
          method: "POST",
          body: JSON.stringify({
            items: inputs.slice(start, start + itemsPerCheck),
          }),
        },
      );
      checked.push(...reply.items.map(record));
    }
    return checked;
  }

  /** Streams the state of listing results; cards stay usable without it. */
  async function checkCards(media: MediaSummary[]) {
    const titles = media.filter(
      (item) => item.media_type === "movie" || item.media_type === "tv",
    );
    try {
      await streamAvailability(
        titles.map((item) => mediaInput(item)),
        record,
      );
    } catch (reason) {
      console.warn("Availability could not be checked", reason);
    }
  }

  const checkEpisodes = (episodes: Episode[], signal: AbortSignal) =>
    streamAvailability(
      episodes.map((episode) => mediaInput(episode, "episode")),
      record,
      signal,
    );

  /** Records titles that come from the library itself. */
  function markDownloaded(media: MediaSummary[]) {
    for (const item of media) record({ ...mediaInput(item), available: true });
  }

  return {
    availability,
    categories,
    check,
    checkCards,
    checkEpisodes,
    integrations,
    loadStatus,
    markDownloaded,
  };
}

export type AvailabilityStore = ReturnType<typeof createAvailabilityStore>;
export const availabilityKey: InjectionKey<AvailabilityStore> =
  Symbol("availability");
