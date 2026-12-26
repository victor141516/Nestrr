<script setup lang="ts">
import { computed } from "vue";
import { artwork } from "../shared/api/artwork";
import { session } from "../shared/api/session";
import { t } from "../shared/i18n";
import AppIcon from "../shared/ui/AppIcon.vue";
import CustomListMenu from "./CustomListMenu.vue";
import { listName } from "./listsStore";
import type { ListMembership, MediaList, MediaListItem } from "./mediaLists";

const props = withDefaults(
  defineProps<{
    item: MediaListItem;
    lists: MediaList[];
    memberships: ListMembership[];
    pending?: boolean;
    busyListId?: number;
  }>(),
  { pending: false, busyListId: 0 },
);
const emit = defineEmits<{
  (event: "toggle-list", list: MediaList): void;
  (event: "new-list"): void;
}>();

const systemLists = computed(() =>
  props.lists.filter((list) => Boolean(list.systemKey)),
);
const year = computed(() => props.item.releaseDate?.slice(0, 4));
const addedDate = computed(() => {
  if (!props.item.addedAt) return "";
  const date = new Date(props.item.addedAt);
  if (Number.isNaN(date.getTime())) return "";
  return new Intl.DateTimeFormat(session.user?.language || undefined, {
    dateStyle: "medium",
  }).format(date);
});

function listed(list: MediaList) {
  return props.memberships.some((membership) => membership.listId === list.id);
}
</script>

<template>
  <article :class="['list-media-row', { 'pending-removal': pending }]">
    <RouterLink
      class="list-row-poster"
      :to="`/${item.mediaType}/${item.tmdbId}`"
      :aria-label="item.title"
    >
      <img
        v-if="item.posterPath"
        :src="artwork(item.posterPath)"
        :alt="item.title"
        loading="lazy"
      />
      <span v-else class="poster-placeholder">
        <AppIcon :name="item.mediaType === 'tv' ? 'tv' : 'film'" :size="28" />
      </span>
    </RouterLink>

    <div class="list-row-copy">
      <RouterLink
        class="list-row-title"
        :to="`/${item.mediaType}/${item.tmdbId}`"
      >
        {{ item.title }}
      </RouterLink>
      <small v-if="year || item.voteAverage" class="list-row-facts">
        <span v-if="year">{{ year }}</span>
        <span v-if="item.voteAverage" class="card-rating card-rating-tmdb"
          ><AppIcon name="star" :size="13" />{{
            item.voteAverage.toFixed(1)
          }}</span
        >
      </small>
      <p v-if="item.overview">{{ item.overview }}</p>
      <small v-if="addedDate" class="list-row-date">
        <AppIcon name="clock" :size="15" />{{ t("dateAdded") }} ·
        <time :datetime="item.addedAt">{{ addedDate }}</time>
      </small>
    </div>

    <div class="list-row-actions" :aria-label="t('listActions')">
      <button
        v-for="list in systemLists"
        :key="list.id"
        type="button"
        :class="['list-row-action', list.systemKey, { active: listed(list) }]"
        :aria-label="listName(list)"
        :title="listName(list)"
        :aria-pressed="listed(list)"
        :disabled="busyListId === list.id"
        @click="emit('toggle-list', list)"
      >
        <AppIcon :name="list.icon" />
      </button>

      <CustomListMenu
        :lists="lists"
        :is-listed="listed"
        :busy-list-id="busyListId"
        @toggle="emit('toggle-list', $event)"
        @create="emit('new-list')"
      />
    </div>
  </article>
</template>
