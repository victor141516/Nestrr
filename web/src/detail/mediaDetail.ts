import type { MediaSummary } from "../media/types";
import type { TMDBCountry, TMDBNamedItem } from "./mediaMetadata";

export type Season = {
  id: number;
  season_number: number;
  name?: string;
  episode_count?: number;
  air_date?: string | null;
};

/** The fields read from the TMDB document of a movie, show or collection. */
export type MediaDetail = MediaSummary & {
  runtime?: number;
  genres?: TMDBNamedItem[];
  production_companies?: TMDBNamedItem[];
  production_countries?: TMDBCountry[];
  belongs_to_collection?: {
    id: number;
    name: string;
    backdrop_path?: string | null;
  } | null;
  /** Shows only. */
  seasons?: Season[];
  /** Collections only. */
  parts?: MediaSummary[];
};

/** The movies of a collection in the order in which they came out. */
export function collectionParts(collection: MediaDetail): MediaSummary[] {
  const released = (part: MediaSummary) => part.release_date || "9999";
  return (collection.parts || [])
    .map((part) => ({ ...part, media_type: "movie" }))
    .sort((a, b) => released(a).localeCompare(released(b)));
}
