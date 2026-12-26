<script setup lang="ts">
import { computed } from "vue";
import type { RouteLocationRaw } from "vue-router";
import { availabilityKey } from "../availability/availabilityStore";
import TorrentDownloadProgress from "../availability/torrents/TorrentDownloadProgress.vue";
import { torrentsKey } from "../availability/torrents/torrentActions";
import { exploreQuery } from "../explore/discoverState";
import { createMovieFilters } from "../explore/movieFilters";
import { listEditorKey } from "../lists/listEditor";
import { listsKey } from "../lists/listsStore";
import { mediaKey, mediaTitle, mediaYear } from "../media/media";
import { playbackKey } from "../playback/playbackHost";
import type { Playable } from "../playback/playbackRoute";
import { artwork } from "../shared/api/artwork";
import { rottenTomatoesKey } from "../shared/features";
import { formatSeconds } from "../shared/format";
import { t } from "../shared/i18n";
import { injectRequired } from "../shared/inject";
import { toastKey } from "../shared/toast";
import AppIcon from "../shared/ui/AppIcon.vue";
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

const props = defineProps<{ detail: MediaDetail }>();
const {
  credits,
  currentAvailability,
  currentProgress,
  keywords: detailKeywords,
  kind,
  refresh,
} = injectRequired(detailKey);
const { integrations } = injectRequired(availabilityKey);
const torrents = injectRequired(torrentsKey);
const playback = injectRequired(playbackKey);
const lists = injectRequired(listsKey);
const listEditor = injectRequired(listEditorKey);
const rottenTomatoesEnabled = injectRequired(rottenTomatoesKey);
const { guard } = injectRequired(toastKey);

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

const systemLists = [
  { key: "favorites", icon: "heart", label: "favorites" },
  { key: "watch-later", icon: "bookmark", label: "watchLater" },
  { key: "watched", icon: "checks", label: "watched" },
] as const;
const systemKeys = computed(() =>
  lists.systemKeysFor(kind.value, props.detail.id),
);
const customLists = computed(() =>
  lists.lists.value.filter((list) => !list.systemKey),
);
const isListed = (listId: number) =>
  Boolean(lists.membershipIn(listId, kind.value, props.detail.id));
const toggleList = guard(lists.toggle);
const toggleSystemList = guard(lists.toggleSystem);
</script>

<template>
  <div
    class="detail-hero"
    :style="{
      backgroundImage: `linear-gradient(90deg,#060a12 2%,rgba(6,10,18,.86) 52%,rgba(6,10,18,.2)),linear-gradient(0deg,#060a12 0%,transparent 35%),url(${artwork(detail.backdrop_path, 'original')})`,
    }"
  >
    <p class="eyebrow">
      {{
        kind === "movie"
          ? t("movie")
          : kind === "tv"
            ? t("show")
            : t("collection")
      }}
      · {{ mediaYear(detail) }}
    </p>
    <img class="detail-poster" :src="artwork(detail.poster_path)" alt="" />
    <div class="detail-copy">
      <h1>{{ mediaTitle(detail) }}</h1>
      <div class="facts">
        <span
          v-if="titleKind"
          :class="['availability-fact', availabilityFact.state]"
        >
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
      <div class="overview-wrap">
        <p class="overview">{{ detail.overview }}</p>
        <button
          class="metadata-refresh"
          :aria-label="t('refresh')"
          :title="t('refresh')"
          @click="refresh"
        >
          <AppIcon name="refresh" />
        </button>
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
      <div
        v-if="titleKind"
        class="title-list-actions"
        :aria-label="t('listActions')"
      >
        <button
          v-for="entry in systemLists"
          :key="entry.key"
          :class="{ active: systemKeys.includes(entry.key) }"
          :aria-pressed="systemKeys.includes(entry.key)"
          :title="t(entry.label)"
          @click="toggleSystemList(entry.key, detail, titleKind)"
        >
          <AppIcon :name="entry.icon" /><span>{{ t(entry.label) }}</span>
        </button>
        <details class="custom-list-menu">
          <summary :title="t('customLists')">
            <AppIcon name="list" /><span>{{ t("customLists") }}</span>
          </summary>
          <div>
            <button
              v-for="list in customLists"
              :key="list.id"
              :class="{ selected: isListed(list.id) }"
              @click="toggleList(list, detail, titleKind)"
            >
              <AppIcon :name="isListed(list.id) ? 'check' : 'plus'" />
              {{ list.name }}
            </button>
            <button class="create-inline-list" @click="listEditor.create">
              <AppIcon name="plus" />{{ t("newList") }}
            </button>
          </div>
        </details>
      </div>
      <div class="actions detail-actions">
        <TorrentDownloadProgress
          v-if="torrent && titleKind"
          :torrent="torrent"
          :forcing="torrents.forcing[mediaKey(titleKind, detail.id)]"
          @force-start="torrents.force(detail, titleKind)"
        />
        <template v-else>
          <button
            v-if="
              movie &&
              integrations.plarr?.healthy &&
              currentAvailability?.playerUrl
            "
            class="primary icon-action"
            data-tv-play
            :aria-label="playLabel"
            :title="playLabel"
            @click="playback.play(movie)"
          >
            <AppIcon name="play" />
          </button>
          <button
            v-if="
              movie &&
              integrations.plarr?.healthy &&
              currentAvailability?.playerUrl
            "
            class="secondary icon-action"
            :aria-label="t('watchParty')"
            :title="t('watchParty')"
            @click="playback.createWatchParty(movie)"
          >
            <AppIcon name="users" />
          </button>
          <details
            v-if="
              movie &&
              integrations.plarr?.healthy &&
              currentAvailability?.originalDownloadUrl
            "
            class="download-menu icon-action"
          >
            <summary :aria-label="t('download')" :title="t('download')">
              <AppIcon name="downloadFile" />
            </summary>
            <button @click="playback.download(movie)">
              {{ t("originalQuality") }}
            </button>
            <button
              v-for="resolution in ['1080p', '720p', '480p', '360p', '240p']"
              :key="resolution"
              @click="playback.download(movie, resolution)"
            >
              {{ resolution }} MP4
            </button>
          </details>
          <button
            v-if="
              titleKind &&
              integrations.jackett?.healthy &&
              integrations.qbittorrent?.healthy &&
              !currentAvailability?.available
            "
            class="torrent-search-action"
            :aria-label="t('searchTorrent')"
            :title="t('searchTorrent')"
            @click="torrents.openSearch(detail, titleKind)"
          >
            <AppIcon name="search" /><span>{{ t("searchTorrent") }}</span>
          </button>
        </template>
      </div>
      <p
        v-if="!integrations.plarr?.healthy && currentAvailability?.available"
        class="inline-message warning"
      >
        <AppIcon name="alert" />{{ t("plarrUnavailable") }}
      </p>
    </div>
  </div>
</template>

<style scoped>
.detail-metadata {
  display: flex;
  max-width: 800px;
  flex-wrap: wrap;
  gap: 0.5rem;
  margin: -0.35rem 0 1.2rem;
}

@media (max-width: 760px) {
  .detail-metadata {
    flex-direction: column;
    align-items: flex-start;
  }
}
</style>
