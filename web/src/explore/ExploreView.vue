<script setup lang="ts">
import { shallowRef, useTemplateRef, watch } from "vue";
import MediaGrid from "../cards/MediaGrid.vue";
import ContinueWatching from "../progress/ContinueWatching.vue";
import { continueWatchingKey } from "../progress/continueWatchingStore";
import { rottenTomatoesKey } from "../shared/features";
import { t } from "../shared/i18n";
import { injectRequired } from "../shared/inject";
import AppIcon from "../shared/ui/AppIcon.vue";
import { exploreKey } from "./exploreStore";
import ExploreToolbar from "./ExploreToolbar.vue";
import { useInfiniteScroll } from "./useInfiniteScroll";

const { items: continueItems } = injectRequired(continueWatchingKey);
const rottenTomatoesEnabled = injectRequired(rottenTomatoesKey);
const {
  appliedFilterChips,
  applyMovieFilters,
  busy,
  canAutoLoad,
  changeExploreSort,
  downloadedOnly,
  error,
  exploreSort,
  filterOptionsLoading,
  filterPanelOpen,
  hasMoreSearchResults,
  items,
  loadMoreSearchResults,
  loadingMore,
  movieCountries,
  movieFilterCount,
  movieFilterDraft,
  movieGenres,
  query,
  removeMovieFilter,
  resetMovieFilters,
  resultsTransitioning,
  retry,
  searchStarted,
  searchTotalResults,
  searchType,
  selectSearchType,
  setDownloadedOnly,
  settleSearch,
  toggleFilterPanel,
} = injectRequired(exploreKey);

useInfiniteScroll(loadMoreSearchResults, () => canAutoLoad.value);

const resultsShell = useTemplateRef<HTMLElement>("resultsShell");
const preservedResultsHeight = shallowRef<number | null>(null);

watch(
  resultsTransitioning,
  (transitioning, _previous, onCleanup) => {
    if (transitioning) {
      const height = resultsShell.value?.getBoundingClientRect().height || 0;
      if (height > 0) preservedResultsHeight.value = height;
      return;
    }
    const release = window.setTimeout(() => {
      preservedResultsHeight.value = null;
    }, 140);
    onCleanup(() => window.clearTimeout(release));
  },
  { flush: "sync" },
);
</script>

<template>
  <ContinueWatching :items="continueItems" />

  <section
    class="content section-block search-page explore-page home-discover"
    :class="{ 'after-continue': continueItems.length }"
  >
    <div class="section-heading">
      <component :is="continueItems.length ? 'h2' : 'h1'">{{
        t("discover")
      }}</component>
    </div>
    <ExploreToolbar
      v-model:query="query"
      v-model:sort="exploreSort"
      :search-type="searchType"
      :downloaded-only="downloadedOnly"
      :busy="busy"
      :filter-panel-open="filterPanelOpen"
      :movie-filter-count="movieFilterCount"
      :movie-filter-draft="movieFilterDraft"
      :movie-genres="movieGenres"
      :movie-countries="movieCountries"
      :filter-options-loading="filterOptionsLoading"
      :rotten-tomatoes-enabled="rottenTomatoesEnabled"
      @submit="settleSearch"
      @settle="settleSearch"
      @select-type="selectSearchType"
      @toggle-filters="toggleFilterPanel"
      @change-sort="changeExploreSort"
      @set-downloaded-only="setDownloadedOnly"
      @apply-filters="applyMovieFilters"
      @reset-filters="resetMovieFilters"
    />
    <div v-if="appliedFilterChips.length" class="active-filter-bar">
      <div>
        <button
          v-for="chip in appliedFilterChips"
          :key="chip.group"
          class="filter-chip"
          :aria-label="`${t('removeFilter')} ${chip.label}`"
          @click="removeMovieFilter(chip.group)"
        >
          {{ chip.label }} <AppIcon name="x" :size="13" />
        </button>
      </div>
      <button class="clear-filter-button" @click="resetMovieFilters()">
        {{ t("clearAll") }}
      </button>
    </div>
    <div
      ref="resultsShell"
      :class="[
        'explore-results-shell',
        { 'is-transitioning': resultsTransitioning },
      ]"
      :style="{
        minHeight:
          preservedResultsHeight === null
            ? undefined
            : `${preservedResultsHeight}px`,
      }"
    >
      <div v-if="searchStarted && !busy" class="results-summary">
        <b>{{ searchTotalResults.toLocaleString() }} {{ t("results") }}</b>
      </div>
      <p v-if="error" class="inline-message error" role="alert">
        <AppIcon name="alert" />{{ error }}
        <button @click="retry">
          {{ t("retry") }}
        </button>
      </p>
      <div v-if="busy && !items.length" class="checking-line">
        <span class="mini-spinner" />{{ t("searching") }}
      </div>
      <MediaGrid
        v-else-if="items.length"
        class="search-results"
        :items="items"
      />
      <div v-else-if="searchStarted && !busy" class="empty-state">
        <AppIcon name="search" :size="32" />
        <h2>{{ t("noResults") }}</h2>
      </div>
      <div v-if="hasMoreSearchResults && !busy" class="load-more">
        <button :disabled="loadingMore" @click="loadMoreSearchResults">
          <AppIcon v-if="loadingMore" class="spin" name="loader" /><span>{{
            loadingMore ? t("loading") : t("loadMore")
          }}</span>
        </button>
      </div>
    </div>
  </section>
</template>
