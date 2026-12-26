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
  belongs_to_collection?: { id: number; name: string } | null;
  /** Shows only. */
  seasons?: Season[];
  /** Collections only. */
  parts?: MediaSummary[];
};
