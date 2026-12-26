<script setup lang="ts">
import { t } from "../shared/i18n";
import { injectRequired } from "../shared/inject";
import AppIcon from "../shared/ui/AppIcon.vue";
import PopoverMenu from "../shared/ui/PopoverMenu.vue";
import { playbackKey } from "./playbackHost";
import type { Playable } from "./playbackRoute";

defineProps<{ playable: Playable }>();
const playback = injectRequired(playbackKey);

/** Undefined is the file as it is. */
const qualities = [undefined, "1080p", "720p", "480p", "360p", "240p"];
</script>

<template>
  <PopoverMenu class="download-menu icon-action" :label="t('download')">
    <template #trigger><AppIcon name="downloadFile" /></template>
    <template #default="{ close }">
      <button
        v-for="quality in qualities"
        :key="quality"
        @click="
          close({ restoreFocus: true });
          playback.download(playable, quality);
        "
      >
        {{ quality ? `${quality} MP4` : t("originalQuality") }}
      </button>
    </template>
  </PopoverMenu>
</template>
