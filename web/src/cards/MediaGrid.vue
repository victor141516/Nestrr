<script setup lang="ts">
import { availabilityKey } from "../availability/availabilityStore";
import { listsKey } from "../lists/listsStore";
import { mediaKey, summaryKind } from "../media/media";
import type { MediaSummary } from "../media/types";
import { progressKey } from "../progress/progressStore";
import { injectRequired } from "../shared/inject";
import MediaCard from "./MediaCard.vue";

defineProps<{ items: readonly MediaSummary[] }>();

const { availability } = injectRequired(availabilityKey);
const { systemKeysFor } = injectRequired(listsKey);
const { startedFor } = injectRequired(progressKey);
</script>

<template>
  <div class="media-grid">
    <MediaCard
      v-for="item in items"
      :key="mediaKey(summaryKind(item), item.id)"
      :m="item"
      :to="`/${summaryKind(item)}/${item.id}`"
      :availability="availability[mediaKey(summaryKind(item), item.id)]"
      :memberships="systemKeysFor(summaryKind(item), item.id)"
      :started="startedFor(summaryKind(item), item.id)"
    />
  </div>
</template>
