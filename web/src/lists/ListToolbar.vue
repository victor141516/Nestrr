<script setup lang="ts">
import { computed } from "vue";
import AppIcon from "../shared/ui/AppIcon.vue";
import { t } from "../shared/i18n";
import type { ListDirection, ListSort } from "./listViewState";
import MediaTypeSwitch from "../media/MediaTypeSwitch.vue";
import type { CatalogMediaType } from "../media/mediaType";
import SortControl from "../shared/ui/SortControl.vue";

defineProps<{
  mediaType: CatalogMediaType;
  sort: ListSort;
  direction: ListDirection;
}>();
const emit = defineEmits<{
  selectMediaType: [value: CatalogMediaType];
  selectSort: [value: ListSort];
  toggleDirection: [];
}>();

const sortOptions = computed(() => [
  { value: "addedAt" as const, label: t("dateAdded") },
  { value: "title" as const, label: t("titleLabel") },
  { value: "releaseDate" as const, label: t("releaseDate") },
  { value: "rating" as const, label: t("rating") },
  { value: "popularity" as const, label: t("popularity") },
  { value: "runtime" as const, label: t("runtime") },
]);
</script>

<template>
  <div class="list-toolbar">
    <MediaTypeSwitch
      :model-value="mediaType"
      :label="t('contentType')"
      @change="emit('selectMediaType', $event)"
    />
    <SortControl
      :model-value="sort"
      :label="t('sortBy')"
      :options="sortOptions"
      @change="emit('selectSort', $event)"
    />
    <button
      class="sort-direction"
      :aria-label="t('sortDirection')"
      :title="t('sortDirection')"
      @click="emit('toggleDirection')"
    >
      <AppIcon name="arrowUp" :class="{ descending: direction === 'desc' }" />
    </button>
  </div>
</template>

<style scoped>
.list-toolbar {
  display: flex;
  align-items: center;
  gap: 0.7rem;
}
.sort-direction {
  width: 44px;
  height: 44px;
  flex: 0 0 44px;
  padding: 0;
}
.sort-direction :deep(.descending) {
  transform: rotate(180deg);
}
@media (max-width: 680px) {
  .list-toolbar {
    display: grid;
    grid-template-columns: minmax(0, 1fr) 44px;
  }
  .list-toolbar > :first-child {
    grid-column: 1 / -1;
  }
}
</style>
