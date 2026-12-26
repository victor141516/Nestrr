<script setup lang="ts">
import { nextTick, useTemplateRef, watch } from "vue";
import MediaGrid from "../cards/MediaGrid.vue";
import type { MediaSummary } from "../media/types";
import { artwork } from "../shared/api/artwork";
import { t } from "../shared/i18n";
import AppIcon from "../shared/ui/AppIcon.vue";
import type { MediaDetail } from "./mediaDetail";

const props = defineProps<{
  collection: NonNullable<MediaDetail["belongs_to_collection"]>;
  /** Null while they are on their way. */
  parts: readonly MediaSummary[] | null;
}>();

const rail = useTemplateRef<HTMLElement>("rail");

// The current movie may be far along a long collection.
watch(
  () => props.parts,
  async () => {
    await nextTick();
    const current = rail.value?.querySelector<HTMLElement>("[aria-current]");
    if (!rail.value || !current) return;
    rail.value.scrollLeft =
      current.offsetLeft - (rail.value.clientWidth - current.offsetWidth) / 2;
  },
  { immediate: true },
);
</script>

<template>
  <section
    class="collection-block"
    :style="{
      '--collection-backdrop': collection.backdrop_path
        ? `url('${artwork(collection.backdrop_path, 'w1280')}')`
        : 'none',
    }"
  >
    <h2>
      <RouterLink :to="`/collection/${collection.id}`">
        {{ collection.name }}<AppIcon name="chevronRight" :size="20" />
      </RouterLink>
      <small v-if="parts?.length">{{ parts.length }} {{ t("titles") }}</small>
    </h2>
    <div
      v-if="!parts || parts.length"
      ref="rail"
      class="collection-rail"
      :aria-busy="!parts"
    >
      <MediaGrid v-if="parts" :items="parts" />
    </div>
  </section>
</template>

<style scoped>
.collection-block {
  --rail-card: 150px;
  overflow: hidden;
  margin-block: 0.5rem 2.5rem;
  border: 1px solid var(--line);
  border-radius: var(--radius);
  /* The names of the movies are over the lower half, which is the plainest. */
  background:
    linear-gradient(0deg, var(--panel) 12%, transparent 75%),
    linear-gradient(
      90deg,
      var(--panel) 10%,
      color-mix(in srgb, var(--panel) 58%, transparent)
    ),
    var(--collection-backdrop) center / cover var(--panel);
}

.collection-block h2 {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 1rem;
  margin: 0;
  padding: 0.75rem 1.25rem 0;
  font-size: 1.3rem;
}

.collection-block h2 a {
  display: inline-flex;
  min-width: 0;
  align-items: center;
  gap: 0.3rem;
}

.collection-block h2 a:hover {
  color: var(--accent);
}

.collection-block h2 small {
  flex: 0 0 auto;
  font-family: inherit;
  color: var(--text-secondary);
  font-size: 0.82rem;
  font-weight: 600;
  letter-spacing: 0;
}

/* Its height is known, so that nothing moves when the movies arrive. */
.collection-rail {
  position: relative;
  min-height: calc(var(--rail-card) * 1.5 + 5.1rem);
  overflow-x: auto;
  overscroll-behavior-inline: contain;
  padding: 0.6rem 1.25rem 1rem;
  scrollbar-width: thin;
}

.collection-rail :deep(.media-grid) {
  grid-auto-columns: var(--rail-card);
  grid-auto-flow: column;
  grid-template-columns: none;
  justify-content: start;
  gap: 1rem;
}

.collection-rail :deep([aria-current] .poster) {
  border-color: transparent;
  box-shadow: 0 0 0 3px var(--accent);
}

.collection-rail :deep([aria-current] > b) {
  color: var(--accent);
}

@media (max-width: 760px) {
  .collection-block {
    --rail-card: 118px;
  }

  .collection-block h2 {
    padding: 0.4rem 1rem 0;
    font-size: 1.1rem;
  }

  .collection-rail {
    padding-inline: 1rem;
  }

  .collection-rail :deep(.media-grid) {
    gap: 0.8rem;
  }
}
</style>
