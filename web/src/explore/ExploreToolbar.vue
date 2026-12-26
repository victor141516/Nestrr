<script setup lang="ts">
import { computed } from "vue";
import type { CatalogMediaType } from "../media/mediaType";
import BooleanSwitch from "../shared/ui/BooleanSwitch.vue";
import type { ExploreSort } from "./exploreSort";
import ExploreFiltersControl from "./ExploreFiltersControl.vue";
import { t } from "../shared/i18n";
import MediaTypeSwitch from "../media/MediaTypeSwitch.vue";
import type { FilterOption, MovieFilters } from "./movieFilters";
import type { CountryOption } from "./productionCountries";
import SearchControl from "../shared/ui/SearchControl.vue";
import SortControl from "../shared/ui/SortControl.vue";

defineProps<{
  searchType: CatalogMediaType;
  sort: ExploreSort;
  downloadedOnly: boolean;
  busy: boolean;
  filterPanelOpen: boolean;
  movieFilterCount: number;
  movieFilterDraft: MovieFilters;
  movieGenres: FilterOption[];
  movieCountries: CountryOption[];
  filterOptionsLoading: boolean;
  rottenTomatoesEnabled: boolean;
}>();

const query = defineModel<string>("query", { required: true });
const sortOptions = computed(() => [
  { value: "popularity" as const, label: t("popularity") },
  { value: "release" as const, label: t("releaseDate") },
  { value: "rating" as const, label: t("rating") },
  { value: "title" as const, label: t("titleLabel") },
]);

const emit = defineEmits<{
  submit: [];
  settle: [];
  selectType: [type: CatalogMediaType];
  toggleFilters: [];
  changeSort: [sort: ExploreSort];
  setDownloadedOnly: [value: boolean];
  applyFilters: [filters: MovieFilters];
  resetFilters: [filters: MovieFilters];
}>();
</script>

<template>
  <div class="explore-toolbar" :aria-busy="busy">
    <SearchControl
      v-model="query"
      class="explore-search-control"
      :placeholder="t('searchPlaceholder')"
      :action-label="t('search')"
      @submit="emit('submit')"
      @settle="emit('settle')"
    />
    <MediaTypeSwitch
      class="explore-media-type"
      :model-value="searchType"
      :label="t('contentType')"
      @update:model-value="emit('selectType', $event)"
    />
    <SortControl
      :model-value="sort"
      class="explore-sort-control"
      :label="t('sortBy')"
      :options="sortOptions"
      @update:model-value="emit('changeSort', $event)"
    />
    <BooleanSwitch
      class="explore-downloaded-control"
      :model-value="downloadedOnly"
      :label="t('downloadedOnly')"
      @update:model-value="emit('setDownloadedOnly', $event)"
    />
    <ExploreFiltersControl
      :open="filterPanelOpen"
      :active-count="movieFilterCount"
      :filters="movieFilterDraft"
      :genres="movieGenres"
      :countries="movieCountries"
      :loading="filterOptionsLoading"
      :media-type="searchType"
      :rotten-tomatoes-enabled="rottenTomatoesEnabled"
      @toggle="emit('toggleFilters')"
      @apply="emit('applyFilters', $event)"
      @reset="emit('resetFilters', $event)"
    />
  </div>
</template>

<style scoped>
.explore-toolbar {
  display: grid;
  grid-template-columns: minmax(320px, 1fr) auto auto auto auto;
  grid-template-areas:
    "search type filters sort downloaded"
    "panel panel panel panel panel";
  align-items: start;
  gap: 0.7rem;
}
.explore-search-control {
  grid-area: search;
}
.explore-media-type {
  grid-area: type;
}
.explore-sort-control {
  grid-area: sort;
}
.explore-downloaded-control {
  grid-area: downloaded;
}
@media (max-width: 1180px) {
  .explore-toolbar {
    grid-template-columns: 1fr auto auto auto;
    grid-template-areas:
      "search search search search"
      "type filters sort downloaded"
      "panel panel panel panel";
  }
}
@media (max-width: 760px) {
  .explore-toolbar {
    grid-template-columns: repeat(12, minmax(0, 1fr));
    grid-template-areas:
      "search search search search search search search search search search search search"
      "type type type type type type type type filters filters filters filters"
      "sort sort sort sort sort sort downloaded downloaded downloaded downloaded downloaded downloaded"
      "panel panel panel panel panel panel panel panel panel panel panel panel";
    gap: 0.6rem;
  }
}
</style>
