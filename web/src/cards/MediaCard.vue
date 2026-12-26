<script setup lang="ts">
import { computed } from "vue";
import { artwork } from "../shared/api/artwork";
import { t } from "../shared/i18n";
import AppIcon from "../shared/ui/AppIcon.vue";
import { mediaTitle, mediaYear } from "../media/media";
import type { MediaSummary } from "../media/types";

const props = withDefaults(
  defineProps<{
    m: MediaSummary;
    availability?: { available: boolean; state: string };
    to: string;
    memberships?: string[];
    started?: boolean;
  }>(),
  { memberships: () => [], started: false },
);

const listIndicators = [
  { key: "favorites", icon: "heart", label: "favorites" },
  { key: "watch-later", icon: "bookmark", label: "watchLater" },
  { key: "watched", icon: "checks", label: "watched" },
] as const;
const indicators = computed(() => [
  ...listIndicators.filter(({ key }) => props.memberships.includes(key)),
  ...(props.started
    ? [{ key: "started", icon: "started", label: "started" } as const]
    : []),
]);

const state = computed(() =>
  props.availability?.state === "partial"
    ? "partial"
    : props.availability?.available
      ? "available"
      : "remote",
);
const stateLabel = computed(() =>
  t(
    state.value === "available"
      ? "downloaded"
      : state.value === "partial"
        ? "partial"
        : "unavailable",
  ),
);
const tmdbScore = computed(() => Number(props.m.vote_average || 0).toFixed(1));
const rottenTomatoesScore = computed(() => {
  const score = props.m.rotten_tomatoes_score ?? NaN;
  return score >= 0 && score <= 100 ? Math.round(score) : null;
});
</script>

<template>
  <RouterLink class="media-card" :to="to">
    <div class="poster">
      <img
        v-if="m.poster_path"
        :src="artwork(m.poster_path)"
        loading="lazy"
        :alt="mediaTitle(m)"
      />
      <div v-else class="poster-placeholder">
        <AppIcon name="film" :size="28" />
      </div>
      <span
        :class="['card-status-indicator', state]"
        :aria-label="stateLabel"
        :title="stateLabel"
        ><AppIcon
          :name="
            state === 'available'
              ? 'checked'
              : state === 'partial'
                ? 'status'
                : 'download'
          "
          :size="15"
      /></span>
      <span v-if="indicators.length" class="card-list-indicators">
        <span
          v-for="indicator in indicators"
          :key="indicator.key"
          :class="['card-list-indicator', indicator.key]"
          :aria-label="t(indicator.label)"
          :title="t(indicator.label)"
          ><AppIcon :name="indicator.icon" :size="14"
        /></span>
      </span>
      <span class="card-play"><AppIcon name="play" :size="18" /></span>
    </div>
    <b>{{ mediaTitle(m) }}</b>
    <small>
      <span>{{ mediaYear(m) }}</span>
      <span class="card-ratings">
        <i
          v-if="m.vote_average"
          class="card-rating card-rating-tmdb"
          :aria-label="`TMDB: ${tmdbScore}`"
          :title="`TMDB: ${tmdbScore}`"
          ><AppIcon name="star" :size="13" />{{ tmdbScore }}</i
        >
        <i
          v-if="rottenTomatoesScore !== null"
          class="card-rating card-rating-rotten"
          :aria-label="`${t('rottenTomatoes')}: ${rottenTomatoesScore}%`"
          :title="t('rottenTomatoes')"
          ><AppIcon name="tomato" :size="13" />{{ rottenTomatoesScore }}%</i
        >
      </span>
    </small>
  </RouterLink>
</template>
