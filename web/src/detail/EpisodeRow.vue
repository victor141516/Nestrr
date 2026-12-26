<script setup lang="ts">
import { computed } from "vue";
import { availabilityKey } from "../availability/availabilityStore";
import TorrentDownloadProgress from "../availability/torrents/TorrentDownloadProgress.vue";
import { torrentsKey } from "../availability/torrents/torrentActions";
import { mediaKey } from "../media/media";
import type { Episode } from "../media/types";
import DownloadMenu from "../playback/DownloadMenu.vue";
import { playbackKey } from "../playback/playbackHost";
import type { Playable } from "../playback/playbackRoute";
import { progressKey, progressPercent } from "../progress/progressStore";
import { artwork } from "../shared/api/artwork";
import { session } from "../shared/api/session";
import { formatDay } from "../shared/format";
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
const canPlay = computed(
  () => available.value && Boolean(integrations.plarr?.healthy),
);
const facts = computed(() =>
  [
    formatDay(props.episode.air_date, session.user?.language),
    props.episode.runtime ? `${props.episode.runtime} ${t("minutes")}` : "",
  ].filter(Boolean),
);
const image = computed(() => episodeImagePath(props.episode, props.show));
</script>

<template>
  <article :class="{ watched: progress?.watched, unavailable: !available }">
    <component
      :is="canPlay ? 'button' : 'div'"
      class="episode-visual"
      :aria-label="canPlay ? playLabel : undefined"
      :title="canPlay ? playLabel : undefined"
      @click="canPlay && playback.play(playable)"
    >
      <img v-if="image" :src="artwork(image)" alt="" loading="lazy" />
      <AppIcon v-else name="tv" :size="26" />
      <span v-if="canPlay" class="episode-play"
        ><AppIcon name="play" :size="18"
      /></span>
      <span v-if="percent && !progress?.watched" class="bar"
        ><i :style="{ width: `${percent}%` }"
      /></span>
    </component>
    <div class="episode-copy">
      <b>{{
        episodeDisplayTitle(t("episode"), episode.episode_number, episode.name)
      }}</b>
      <small class="episode-facts">
        <span v-if="progress?.watched" class="yes"
          ><AppIcon name="checks" :size="14" />{{ t("watched") }}</span
        >
        <span v-else-if="percent" class="downloading"
          >{{ Math.round(percent) }}%</span
        >
        <!-- That it is downloaded is already told by being able to play it. -->
        <span v-if="!canPlay" :class="{ yes: available, downloading: torrent }"
          ><AppIcon :name="state.icon" :size="14" />{{ t(state.label) }}</span
        >
        <span v-for="fact in facts" :key="fact">{{ fact }}</span>
      </small>
      <p v-if="episode.overview">{{ episode.overview }}</p>
    </div>
    <div class="episode-actions">
      <TorrentDownloadProgress
        v-if="torrent"
        :torrent="torrent"
        :forcing="torrents.forcing[key]"
        @force-start="torrents.force(episode, 'episode')"
      />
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
      <button
        v-if="canPlay"
        class="icon-action"
        :aria-label="t('watchParty')"
        :title="t('watchParty')"
        @click="playback.createWatchParty(playable)"
      >
        <AppIcon name="users" />
      </button>
      <DownloadMenu v-if="canPlay" :playable="playable" />
      <button
        v-if="
          !available &&
          !torrent &&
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
    </div>
  </article>
</template>
