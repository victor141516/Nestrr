<script setup lang="ts">
import { computed } from "vue";
import type { RouteLocationRaw } from "vue-router";
import { availabilityKey } from "../availability/availabilityStore";
import TorrentDownloadProgress from "../availability/torrents/TorrentDownloadProgress.vue";
import { torrentsKey } from "../availability/torrents/torrentActions";
import { exploreQuery } from "../explore/discoverState";
import { createMovieFilters } from "../explore/movieFilters";
import CustomListMenu from "../lists/CustomListMenu.vue";
import { listEditorKey } from "../lists/listEditor";
import { listsKey } from "../lists/listsStore";
import type { MediaList } from "../lists/mediaLists";
import { mediaKey, mediaTitle, mediaYear } from "../media/media";
import { playbackKey } from "../playback/playbackHost";
import type { Playable } from "../playback/playbackRoute";
import { progressKey } from "../progress/progressStore";
import { artwork } from "../shared/api/artwork";
import { rottenTomatoesKey } from "../shared/features";
import { episodeCode, formatSeconds } from "../shared/format";
import { t } from "../shared/i18n";
import { injectRequired } from "../shared/inject";
import AppIcon from "../shared/ui/AppIcon.vue";
import PopoverMenu from "../shared/ui/PopoverMenu.vue";
import { detailKey } from "./detailStore";
import type { MovieCreditPerson } from "./mediaCredits";
import type { MediaDetail } from "./mediaDetail";
import MediaKeywordsMenu from "./MediaKeywordsMenu.vue";
import {
  companyMetadataItems,
  countryMetadataItems,
  genreExploreRoute,
  genreMetadataItems,
  keywordMetadataItems,
} from "./mediaMetadata";
import MediaMetadataGroup from "./MediaMetadataGroup.vue";
import MovieCredits from "./MovieCredits.vue";
import { nextEpisode } from "./nextEpisode";

const props = defineProps<{ detail: MediaDetail }>();
const {
  credits,
  currentAvailability,
  currentProgress,
  parts,
  keywords: detailKeywords,
  kind,
  refresh,
  seasons: { allEpisodes, seasons },
} = injectRequired(detailKey);
const { progressFor } = injectRequired(progressKey);
const { availability, integrations } = injectRequired(availabilityKey);
const torrents = injectRequired(torrentsKey);
const playback = injectRequired(playbackKey);
const lists = injectRequired(listsKey);
const listEditor = injectRequired(listEditorKey);
const rottenTomatoesEnabled = injectRequired(rottenTomatoesKey);

/** Null for a collection, which can be neither listed nor downloaded. */
const titleKind = computed(() =>
  kind.value === "collection" ? null : kind.value,
);
const movie = computed((): Playable | null =>
  kind.value === "movie" ? { kind: "movie", item: props.detail } : null,
);
const torrent = computed(() =>
  currentAvailability.value?.available
    ? undefined
    : currentAvailability.value?.torrent,
);
const availabilityFact = computed(() => {
  if (torrent.value)
    return {
      state: "downloading",
      icon: "loader",
      label: "downloading",
    } as const;
  return currentAvailability.value?.available
    ? ({ state: "available", icon: "checked", label: "downloaded" } as const)
    : ({ state: "remote", icon: "download", label: "unavailable" } as const);
});
const canPlay = computed(() =>
  Boolean(
    movie.value &&
    integrations.plarr?.healthy &&
    currentAvailability.value?.playerUrl,
  ),
);
/** Undefined while it is not known yet, null when there is none. */
const episode = computed(() => {
  if (
    kind.value !== "tv" ||
    !integrations.plarr?.healthy ||
    !currentAvailability.value?.available
  )
    return null;
  const complete = seasons.value.every(
    ({ season, loaded, error }) =>
      season.season_number === 0 || loaded || Boolean(error),
  );
  return nextEpisode(allEpisodes.value, complete, {
    available: ({ id }) => availability[mediaKey("episode", id)]?.available,
    progress: ({ id }) => progressFor("episode", id),
  });
});
const episodeLabel = computed(() => {
  if (!episode.value) return t("play");
  const known = progressFor("episode", episode.value.id);
  const action = t(known?.resumeSeconds ? "resume" : "play");
  return `${action} ${episodeCode(episode.value)}`;
});
const canSearch = computed(
  () =>
    integrations.jackett?.healthy &&
    integrations.qbittorrent?.healthy &&
    !currentAvailability.value?.available,
);
/** A collection goes from its first movie to its last. */
const years = computed(() => {
  if (kind.value !== "collection") return mediaYear(props.detail);
  const known = (parts.value || []).map(mediaYear).filter(Boolean);
  return [...new Set([known[0], known.at(-1)])].filter(Boolean).join("–");
});
const playLabel = computed(() =>
  t(currentProgress.value?.resumeSeconds ? "resume" : "play"),
);

const genres = computed(() =>
  genreMetadataItems(kind.value, props.detail.genres),
);
const genreGroupRoute = computed(() =>
  genreExploreRoute(
    kind.value,
    genres.value.map((genre) => Number(genre.id)),
  ),
);
const companies = computed(() =>
  companyMetadataItems(kind.value, props.detail.production_companies),
);
const countries = computed(() =>
  countryMetadataItems(kind.value, props.detail.production_countries),
);
const keywords = computed(() =>
  keywordMetadataItems(kind.value, detailKeywords.value),
);
const rottenTomatoesScore = computed(() => {
  const score = Number(props.detail.rotten_tomatoes_score);
  return Number.isFinite(score) && score >= 0 && score <= 100
    ? Math.round(score)
    : null;
});
function personExploreRoute(
  person: MovieCreditPerson,
  role: "cast" | "directors",
): RouteLocationRaw {
  const filters = createMovieFilters();
  filters[role] = [{ id: person.id, name: person.name }];
  return { path: "/", query: exploreQuery("movie", "", filters) };
}

/** Undefined is the file as it is. */
const downloadQualities = [undefined, "1080p", "720p", "480p", "360p", "240p"];
const systemLists = [
  { key: "favorites", icon: "heart", label: "favorites" },
  { key: "watch-later", icon: "bookmark", label: "watchLater" },
  { key: "watched", icon: "checks", label: "watched" },
] as const;
const systemKeys = computed(() =>
  lists.systemKeysFor(kind.value, props.detail.id),
);
const isListed = (list: MediaList) =>
  Boolean(lists.membershipIn(list.id, kind.value, props.detail.id));
</script>

<template>
  <div
    :class="['detail-hero', { plain: !detail.backdrop_path }]"
    :style="{
      '--backdrop': detail.backdrop_path
        ? `url('${artwork(detail.backdrop_path, 'original')}')`
        : 'none',
    }"
  >
    <img class="detail-poster" :src="artwork(detail.poster_path)" alt="" />
    <div class="detail-copy">
      <div class="detail-kind">
        <p class="eyebrow">
          {{
            kind === "movie"
              ? t("movie")
              : kind === "tv"
                ? t("show")
                : t("collection")
          }}<template v-if="years"> · {{ years }}</template>
        </p>
        <button
          class="metadata-refresh"
          :aria-label="t('refresh')"
          :title="t('refresh')"
          @click="refresh"
        >
          <AppIcon name="refresh" />
        </button>
      </div>
      <h1>{{ mediaTitle(detail) }}</h1>
      <div v-if="titleKind" class="facts">
        <span :class="['availability-fact', availabilityFact.state]">
          <AppIcon :name="availabilityFact.icon" :size="15" />
          {{ t(availabilityFact.label) }}
        </span>
        <span v-if="detail.vote_average"
          ><AppIcon name="star" :size="15" />{{
            detail.vote_average.toFixed(1)
          }}</span
        >
        <span
          v-if="rottenTomatoesEnabled && rottenTomatoesScore !== null"
          :title="t('rottenTomatoes')"
          ><AppIcon name="tomato" :size="15" />{{ rottenTomatoesScore }}%</span
        >
        <span v-if="detail.runtime"
          ><AppIcon name="clock" :size="15" />{{ detail.runtime }}
          {{ t("minutes") }}</span
        >
        <span v-if="currentProgress?.positionSeconds"
          ><AppIcon name="clock" :size="15" />{{
            formatSeconds(currentProgress.positionSeconds)
          }}</span
        >
      </div>
      <div v-if="titleKind" class="actions detail-actions">
        <TorrentDownloadProgress
          v-if="torrent"
          :torrent="torrent"
          :forcing="torrents.forcing[mediaKey(titleKind, detail.id)]"
          @force-start="torrents.force(detail, titleKind)"
        />
        <template v-else>
          <template v-if="movie && canPlay">
            <button
              class="primary play-action"
              data-tv-play
              @click="playback.play(movie)"
            >
              <AppIcon name="play" />{{ playLabel }}
            </button>
            <button
              class="icon-action"
              :aria-label="t('watchParty')"
              :title="t('watchParty')"
              @click="playback.createWatchParty(movie)"
            >
              <AppIcon name="users" />
            </button>
            <PopoverMenu
              v-if="currentAvailability?.originalDownloadUrl"
              class="download-menu icon-action"
              :label="t('download')"
            >
              <template #trigger><AppIcon name="downloadFile" /></template>
              <template #default="{ close }">
                <button
                  v-for="resolution in downloadQualities"
                  :key="resolution"
                  @click="
                    close({ restoreFocus: true });
                    playback.download(movie, resolution);
                  "
                >
                  {{ resolution ? `${resolution} MP4` : t("originalQuality") }}
                </button>
              </template>
            </PopoverMenu>
          </template>
          <button
            v-if="episode !== null"
            class="primary play-action"
            data-tv-play
            :disabled="!episode"
            :aria-busy="!episode"
            @click="
              episode && playback.play({ kind: 'episode', item: episode })
            "
          >
            <AppIcon
              :name="episode ? 'play' : 'loader'"
              :class="{ spin: !episode }"
            />{{ episodeLabel }}
          </button>
          <button
            v-if="canSearch"
            class="primary torrent-search-action"
            @click="torrents.openSearch(detail, titleKind)"
          >
            <AppIcon name="search" />{{ t("searchTorrent") }}
          </button>
        </template>
        <div class="title-list-actions" :aria-label="t('listActions')">
          <button
            v-for="entry in systemLists"
            :key="entry.key"
            :class="{ active: systemKeys.includes(entry.key) }"
            :aria-label="t(entry.label)"
            :aria-pressed="systemKeys.includes(entry.key)"
            :title="t(entry.label)"
            @click="lists.toggleSystem(entry.key, detail, titleKind)"
          >
            <AppIcon :name="entry.icon" /><span>{{ t(entry.label) }}</span>
          </button>
          <CustomListMenu
            :lists="lists.lists.value"
            :is-listed="isListed"
            @toggle="lists.toggle($event, detail, titleKind)"
            @create="listEditor.create"
          />
        </div>
      </div>
      <p
        v-if="!integrations.plarr?.healthy && currentAvailability?.available"
        class="inline-message warning"
      >
        <AppIcon name="alert" />{{ t("plarrUnavailable") }}
      </p>
      <p v-if="detail.overview" class="overview">{{ detail.overview }}</p>
      <div
        v-if="
          genres.length ||
          companies.length ||
          countries.length ||
          keywords.length
        "
        class="detail-metadata"
      >
        <MediaMetadataGroup
          v-if="genres.length"
          icon="tags"
          :label="t('genres')"
          :icon-label="t('exploreAllGenres')"
          :icon-to="genreGroupRoute"
          :items="genres"
        />
        <MediaMetadataGroup
          v-if="companies.length"
          icon="building"
          :label="t('productionCompanies')"
          :items="companies"
        />
        <MediaMetadataGroup
          v-if="countries.length"
          icon="globe"
          :label="t('productionCountry')"
          :items="countries"
        />
        <MediaKeywordsMenu
          v-if="keywords.length"
          :items="keywords"
          :label="t('keywords')"
          :search-label="t('searchKeywords')"
          :no-results-label="t('noResults')"
        />
      </div>
      <MovieCredits
        v-if="kind === 'movie'"
        :directors="credits.directors"
        :cast="credits.cast"
        :director-label="t('director')"
        :cast-label="t('cast')"
        :director-to="(person) => personExploreRoute(person, 'directors')"
        :cast-to="(person) => personExploreRoute(person, 'cast')"
      />
    </div>
  </div>
</template>

<style scoped>
.detail-metadata {
  display: flex;
  flex-wrap: wrap;
  gap: 0.5rem;
  margin: 1.1rem 0 0;
}
</style>
