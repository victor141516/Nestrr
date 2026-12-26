<script setup lang="ts">
import { computed } from "vue";
import { availabilityKey } from "../availability/availabilityStore";
import TorrentDownloadProgress from "../availability/torrents/TorrentDownloadProgress.vue";
import { torrentsKey } from "../availability/torrents/torrentActions";
import { mediaKey } from "../media/media";
import type { Episode } from "../media/types";
import { playbackKey } from "../playback/playbackHost";
import type { Playable } from "../playback/playbackRoute";
import { progressKey, progressPercent } from "../progress/progressStore";
import { artwork } from "../shared/api/artwork";
import { t } from "../shared/i18n";
import { injectRequired } from "../shared/inject";
import AppIcon from "../shared/ui/AppIcon.vue";
import { episodeImagePath } from "./episodeArtwork";
import type { MediaDetail } from "./mediaDetail";
import { episodeDisplayTitle } from "./seasonState";

const props = defineProps<{ episode: Episode; show: MediaDetail }>();
defineEmits<{ setWatched: [watched: boolean] }>();

const { availability, integrations } = injectRequired(availabilityKey);
const torrents = injectRequired(torrentsKey);
const playback = injectRequired(playbackKey);
const { progressFor } = injectRequired(progressKey);

const key = computed(() => mediaKey("episode", props.episode.id));
const playable = computed((): Playable => ({
  kind: "episode",
  item: props.episode,
}));
const progress = computed(() => progressFor("episode", props.episode.id));
const percent = computed(() => progressPercent(progress.value));
const available = computed(() => Boolean(availability[key.value]?.available));
const torrent = computed(() =>
  available.value ? undefined : availability[key.value]?.torrent,
);
const state = computed(() => {
  if (available.value) return { icon: "checked", label: "downloaded" } as const;
  return torrent.value
    ? ({ icon: "loader", label: "downloading" } as const)
    : ({ icon: "download", label: "unavailable" } as const);
});
const watchedLabel = computed(() =>
  t(progress.value?.watched ? "markUnwatched" : "markWatched"),
);
const playLabel = computed(() =>
  t(progress.value?.resumeSeconds ? "resume" : "play"),
);
const image = computed(() => episodeImagePath(props.episode, props.show));
</script>

<template>
  <article>
    <img v-if="image" :src="artwork(image)" alt="" />
    <div v-else class="episode-image-placeholder" aria-hidden="true">
      <AppIcon name="tv" />
    </div>
    <div class="episode-copy">
      <div class="episode-title">
        <b>{{
          episodeDisplayTitle(
            t("episode"),
            episode.episode_number,
            episode.name,
          )
        }}</b>
        <span v-if="progress?.watched"
          ><AppIcon name="checked" :size="14" />{{ t("watched") }}</span
        >
      </div>
      <p>{{ episode.overview }}</p>
      <div class="episode-state">
        <small
          :class="[available ? 'yes' : 'no', { downloading: Boolean(torrent) }]"
        >
          <AppIcon :name="state.icon" :size="14" />
          {{ t(state.label) }}
        </small>
        <div v-if="progress?.durationSeconds" class="episode-progress">
          <i :style="{ width: `${percent}%` }" />
          <span>{{ Math.round(percent) }}%</span>
        </div>
      </div>
    </div>
    <div class="episode-actions">
      <button
        class="icon-action episode-watched-action"
        :class="{ active: progress?.watched }"
        :aria-pressed="Boolean(progress?.watched)"
        :aria-label="watchedLabel"
        :title="watchedLabel"
        @click="$emit('setWatched', !progress?.watched)"
      >
        <AppIcon name="checks" />
      </button>
      <TorrentDownloadProgress
        v-if="torrent"
        :torrent="torrent"
        :forcing="torrents.forcing[key]"
        @force-start="torrents.force(episode, 'episode')"
      />
      <template v-else>
        <template v-if="available && integrations.plarr?.healthy">
          <button
            class="primary icon-action"
            :aria-label="playLabel"
            :title="playLabel"
            @click="playback.play(playable)"
          >
            <AppIcon name="play" />
          </button>
          <button
            class="secondary icon-action"
            :aria-label="t('watchParty')"
            :title="t('watchParty')"
            @click="playback.createWatchParty(playable)"
          >
            <AppIcon name="users" />
          </button>
        </template>
        <button
          v-if="
            !available &&
            integrations.jackett?.healthy &&
            integrations.qbittorrent?.healthy
          "
          class="icon-action"
          :aria-label="t('searchTorrent')"
          :title="t('searchTorrent')"
          @click="torrents.openSearch(episode, 'episode')"
        >
          <AppIcon name="downloadFile" />
        </button>
      </template>
    </div>
  </article>
</template>
