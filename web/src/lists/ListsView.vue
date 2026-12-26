<script setup lang="ts">
import { shallowRef } from "vue";
import { injectRequired } from "../shared/inject";
import { t } from "../shared/i18n";
import AppIcon from "../shared/ui/AppIcon.vue";
import PageError from "../shared/ui/PageError.vue";
import PageLoader from "../shared/ui/PageLoader.vue";
import BulkListImport from "./BulkListImport.vue";
import ListMediaRow from "./ListMediaRow.vue";
import ListToolbar from "./ListToolbar.vue";
import { listName, listsKey } from "./listsStore";
import { listEditorKey } from "./listEditor";
import { useListPage } from "./useListPage";

const store = injectRequired(listsKey);
const editor = injectRequired(listEditorKey);
const { lists, busyListFor, membershipsFor } = store;
const {
  acceptImported,
  error,
  isPendingRemoval,
  items,
  list: activeList,
  listId,
  load,
  setMediaType,
  setSort,
  toggle,
  toggleDirection,
  view,
} = useListPage(store);

const bulkImportOpen = shallowRef(false);
</script>

<template>
  <PageError v-if="error" :message="error" @retry="load" />
  <PageLoader v-if="listId && !activeList && !error" />
  <section v-else class="content page lists-page">
    <template v-if="!listId">
      <h1 class="sr-only">{{ t("lists") }}</h1>
      <div class="list-overview-grid">
        <RouterLink
          v-for="list in lists"
          :key="list.id"
          :to="`/lists/${list.id}`"
          :class="['list-overview-card', list.color]"
        >
          <span class="list-overview-icon"
            ><AppIcon :name="list.icon" :size="25"
          /></span>
          <div>
            <b>{{ listName(list) }}</b
            ><small>{{ list.itemCount }} {{ t("titles") }}</small>
          </div>
          <AppIcon name="chevronRight" />
        </RouterLink>
        <button class="list-overview-card new" @click="editor.create">
          <span class="list-overview-icon"
            ><AppIcon name="plus" :size="25"
          /></span>
          <b>{{ t("newList") }}</b>
        </button>
      </div>
    </template>
    <template v-else-if="activeList">
      <div class="list-detail-heading">
        <RouterLink class="back-link" to="/lists"
          ><AppIcon name="chevronRight" />{{ t("allLists") }}</RouterLink
        >
        <div class="section-heading">
          <div>
            <h1>
              {{ listName(activeList) }}
            </h1>
            <p>{{ activeList.itemCount }} {{ t("titles") }}</p>
          </div>
          <div class="list-detail-actions">
            <button
              :class="{ primary: bulkImportOpen }"
              :aria-expanded="bulkImportOpen"
              @click="bulkImportOpen = !bulkImportOpen"
            >
              <AppIcon name="plus" />{{ t("bulkAdd") }}
            </button>
            <div v-if="!activeList.systemKey" class="list-management-actions">
              <button
                :aria-label="t('rename')"
                :title="t('rename')"
                @click="editor.change('rename', activeList)"
              >
                <AppIcon name="pencil" />
              </button>
              <button
                class="danger-outline"
                :aria-label="t('delete')"
                :title="t('delete')"
                @click="editor.change('delete', activeList)"
              >
                <AppIcon name="trash" />
              </button>
            </div>
          </div>
        </div>
      </div>
      <BulkListImport
        v-if="bulkImportOpen"
        :list-id="activeList.id"
        @close="bulkImportOpen = false"
        @imported="acceptImported"
        @finished="store.load"
      />
      <ListToolbar
        :media-type="view.mediaType"
        :sort="view.sort"
        :direction="view.direction"
        @select-media-type="setMediaType"
        @select-sort="setSort"
        @toggle-direction="toggleDirection"
      />
      <div v-if="items.length" class="list-media-rows">
        <ListMediaRow
          v-for="item in items"
          :key="`${item.mediaType}:${item.tmdbId}`"
          :item="item"
          :lists="lists"
          :memberships="membershipsFor(item.mediaType, item.tmdbId)"
          :pending="isPendingRemoval(item)"
          :busy-list-id="busyListFor(item.mediaType, item.tmdbId)"
          @toggle-list="toggle($event, item)"
          @new-list="editor.create"
        />
      </div>
      <div v-else class="empty-state">
        <AppIcon :name="activeList.icon" :size="32" />
        <h2>{{ t("emptyList") }}</h2>
      </div>
    </template>
  </section>
</template>
