<script setup lang="ts">
import { artwork } from "../shared/api/artwork";
import { t } from "../shared/i18n";
import AppIcon from "../shared/ui/AppIcon.vue";
import { progressPercent } from "./progressStore";
import type { ContinueItem } from "./continueWatchingStore";

defineProps<{ items: ContinueItem[] }>();
</script>

<template>
  <section v-if="items.length" class="content section-block continue-section">
    <div class="section-heading">
      <h1>{{ t("continue") }}</h1>
    </div>
    <div class="continue-row">
      <RouterLink
        v-for="item in items"
        :key="item.progress.mediaType + item.progress.tmdbId"
        class="progress-card"
        :to="item.to"
      >
        <div
          class="progress-visual"
          :style="
            item.imagePath
              ? {
                  backgroundImage: `url(${artwork(item.imagePath, 'w780')})`,
                }
              : undefined
          "
        >
          <span><AppIcon name="play" /></span>
        </div>
        <div class="progress-copy">
          <div>
            <b>{{ item.title }}</b>
            <small v-if="item.progress.mediaType === 'episode'">
              {{ t("season") }} {{ item.progress.seasonNumber }} ·
              {{ t("episode") }} {{ item.progress.episodeNumber
              }}<template v-if="item.episodeTitle">
                · {{ item.episodeTitle }}</template
              >
            </small>
          </div>
          <small>{{ Math.round(progressPercent(item.progress)) }}%</small>
        </div>
        <div class="bar">
          <i :style="{ width: `${progressPercent(item.progress)}%` }" />
        </div>
      </RouterLink>
    </div>
  </section>
</template>
