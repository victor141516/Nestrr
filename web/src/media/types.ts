import type { CatalogMediaType } from "./mediaType";

/** The catalog kinds that have a page of their own. */
export type TitleKind = CatalogMediaType | "collection";
export type MediaKind = TitleKind | "episode";

/** The fields read from a TMDB listing result. */
export type MediaSummary = {
  id: number;
  media_type?: string;
  title?: string;
  name?: string;
  original_title?: string;
  original_name?: string;
  original_language?: string;
  overview?: string;
  poster_path?: string | null;
  backdrop_path?: string | null;
  release_date?: string;
  first_air_date?: string;
  vote_average?: number;
  vote_count?: number;
  popularity?: number;
  genre_ids?: number[];
  rotten_tomatoes_score?: number | null;
};

/** An episode together with the show it belongs to. */
export type Episode = {
  id: number;
  name?: string;
  overview?: string;
  still_path?: string | null;
  runtime?: number | null;
  air_date?: string | null;
  season_number: number;
  episode_number: number;
  show: string;
  showId: number;
  showOriginalName?: string;
  showOriginalLanguage?: string;
};
