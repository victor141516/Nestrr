import type { Episode, MediaKind, MediaSummary } from "./types";

type Titled = Partial<Pick<MediaSummary, "title" | "name">>;

export const mediaTitle = (media: Titled) => media.title || media.name || "";

export const mediaYear = (
  media: Pick<MediaSummary, "release_date" | "first_air_date">,
) => (media.release_date || media.first_air_date || "").slice(0, 4);

/** The kind of a listing result, which may omit media_type. */
export const summaryKind = (media: MediaSummary) =>
  media.media_type || (media.title ? "movie" : "tv");

/** Identifies a title or an episode across stores: "movie:42". */
export const mediaKey = (kind: string, id: number) => `${kind}:${id}`;

export type MediaInput = {
  kind: "movie" | "show" | "episode";
  tmdbId: number;
  title?: string;
  originalTitle?: string;
  originalLanguage?: string;
  year: number;
  show?: string;
  originalShow?: string;
  showTmdbId?: number;
  season?: number;
  episode?: number;
};

/** The identity the server uses to find a file, a download or a grant. */
export function mediaInput(
  media: MediaSummary & Partial<Episode>,
  kind: MediaKind | string = summaryKind(media),
): MediaInput {
  return {
    kind: kind === "movie" || kind === "episode" ? kind : "show",
    tmdbId: media.id,
    title: media.title,
    originalTitle: media.original_title,
    originalLanguage: media.showOriginalLanguage || media.original_language,
    year: Number(mediaYear(media)) || 0,
    show: media.show || media.name,
    originalShow: media.showOriginalName || media.original_name,
    showTmdbId: media.showId,
    season: media.season_number,
    episode: media.episode_number,
  };
}
