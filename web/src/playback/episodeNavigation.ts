export type EpisodeNavigationCapabilities = {
  hasPrevious: boolean;
  hasNext: boolean;
};

type EpisodeLike = { season_number?: number; episode_number: number };

type SeasonLike = {
  season: { season_number: number; episode_count?: number };
  episodes: readonly EpisodeLike[];
};

function episodeCount({ season, episodes }: SeasonLike): number {
  const declared = Number(season.episode_count);
  if (Number.isFinite(declared) && declared > 0) return declared;
  return Math.max(
    0,
    ...episodes.map((episode) => Number(episode.episode_number || 0)),
  );
}

export function episodeNavigationCapabilities(
  allSeasons: readonly SeasonLike[],
  episode: EpisodeLike,
): EpisodeNavigationCapabilities {
  const seasonNumber = Number(episode.season_number || 0);
  const episodeNumber = Number(episode.episode_number || 0);
  if (seasonNumber <= 0 || episodeNumber <= 0)
    return { hasPrevious: false, hasNext: false };

  const seasons = allSeasons.filter(({ season }) => season.season_number > 0);
  const currentSeason = seasons.find(
    ({ season }) => season.season_number === seasonNumber,
  );
  const loadedEpisodes = currentSeason?.episodes || [];
  const loadedIndex = loadedEpisodes.findIndex(
    (candidate) => Number(candidate.episode_number) === episodeNumber,
  );
  const previousInSeason =
    loadedIndex >= 0 ? loadedIndex > 0 : episodeNumber > 1;
  const nextInSeason =
    loadedIndex >= 0
      ? loadedIndex < loadedEpisodes.length - 1
      : currentSeason !== undefined &&
        episodeNumber < episodeCount(currentSeason);

  return {
    hasPrevious:
      previousInSeason ||
      seasons.some(
        (item) =>
          item.season.season_number < seasonNumber && episodeCount(item) > 0,
      ),
    hasNext:
      nextInSeason ||
      seasons.some(
        (item) =>
          item.season.season_number > seasonNumber && episodeCount(item) > 0,
      ),
  };
}
