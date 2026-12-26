<script setup lang="ts">
import { computed } from "vue";
import { t } from "../shared/i18n";
import AppIcon from "../shared/ui/AppIcon.vue";
import PopoverMenu from "../shared/ui/PopoverMenu.vue";
import type { MediaList } from "./mediaLists";

const props = defineProps<{
  /** All the lists of the user: the system ones have buttons of their own. */
  lists: readonly MediaList[];
  isListed: (list: MediaList) => boolean;
  busyListId?: number;
}>();
defineEmits<{ toggle: [list: MediaList]; create: [] }>();

const customLists = computed(() =>
  props.lists.filter((list) => !list.systemKey),
);
</script>

<template>
  <PopoverMenu
    class="custom-list-menu"
    :label="t('customLists')"
    :active="customLists.some(isListed)"
  >
    <template #trigger>
      <AppIcon name="list" /><span>{{ t("customLists") }}</span>
    </template>
    <button
      v-for="list in customLists"
      :key="list.id"
      type="button"
      :class="{ selected: isListed(list) }"
      :aria-pressed="isListed(list)"
      :disabled="busyListId === list.id"
      @click="$emit('toggle', list)"
    >
      <AppIcon :name="isListed(list) ? 'check' : 'plus'" />{{ list.name }}
    </button>
    <button type="button" class="create-inline-list" @click="$emit('create')">
      <AppIcon name="plus" />{{ t("newList") }}
    </button>
  </PopoverMenu>
</template>
