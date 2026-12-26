<script setup lang="ts">
import { computed, onMounted, provide } from "vue";
import { useRoute, useRouter } from "vue-router";
import {
  availabilityKey,
  createAvailabilityStore,
} from "../availability/availabilityStore";
import {
  createTorrentActions,
  torrentsKey,
} from "../availability/torrents/torrentActions";
import TorrentSearchModal from "../availability/torrents/TorrentSearchModal.vue";
import { useTorrentPolling } from "../availability/torrents/useTorrentPolling";
import { createDetailStore, detailKey } from "../detail/detailStore";
import { createExploreStore, exploreKey } from "../explore/exploreStore";
import { createListEditor, listEditorKey } from "../lists/listEditor";
import ListEditorDialog from "../lists/ListEditorDialog.vue";
import { createListsStore, listsKey } from "../lists/listsStore";
import EmbeddedPlayer from "../playback/EmbeddedPlayer.vue";
import { createPlaybackHost, playbackKey } from "../playback/playbackHost";
import {
  continueWatchingKey,
  createContinueWatchingStore,
} from "../progress/continueWatchingStore";
import { createProgressStore, progressKey } from "../progress/progressStore";
import type { User } from "../shared/api/session";
import { rottenTomatoesKey } from "../shared/features";
import { t } from "../shared/i18n";
import { injectRequired } from "../shared/inject";
import { toastKey } from "../shared/toast";
import AppIcon from "../shared/ui/AppIcon.vue";
import PageError from "../shared/ui/PageError.vue";
import PageLoader from "../shared/ui/PageLoader.vue";
import { televisionEnabled } from "../television/television";
import AppShellHeader from "./AppShellHeader.vue";
import { useDocumentTitle } from "./useDocumentTitle";
import { useRouteLoader } from "./useRouteLoader";

defineProps<{
  user: User;
  impersonating: boolean;
  /** False while the application is still starting. */
  visible: boolean;
}>();
const emit = defineEmits<{
  /** The first page has been loaded, successfully or not. */
  loaded: [];
  logout: [];
  stopImpersonation: [];
}>();

const router = useRouter();
const route = useRoute();
const toast = injectRequired(toastKey);

const availability = createAvailabilityStore();
const progress = createProgressStore();
const lists = createListsStore({ progress, toast });
const listEditor = createListEditor({ router, route, lists });
const continueWatching = createContinueWatchingStore(progress);
const torrents = createTorrentActions({ availability, toast });
const explore = createExploreStore({
  router,
  route,
  availability,
  rottenTomatoesEnabled: injectRequired(rottenTomatoesKey),
});
const detail = createDetailStore({ route, availability, progress, toast });
const playback = createPlaybackHost({
  router,
  route,
  catalog: {
    movie: computed(() =>
      detail.kind.value === "movie" ? detail.detail.value : null,
    ),
    seasons: detail.seasons.seasons,
  },
  availability,
  progress,
  lists,
  toast,
});
const pages = useRouteLoader({
  router,
  route,
  availability,
  progress,
  lists,
  continueWatching,
  explore,
  detail,
});
useTorrentPolling(availability, () => detail.downloads.value);
useDocumentTitle({ route, player: playback.player, detail, lists });

provide(availabilityKey, availability);
provide(progressKey, progress);
provide(listsKey, lists);
provide(listEditorKey, listEditor);
provide(continueWatchingKey, continueWatching);
provide(torrentsKey, torrents);
provide(exploreKey, explore);
provide(detailKey, detail);
provide(playbackKey, playback);

const { autoplay, player } = playback;
const { search: torrentSearch } = torrents;
const { error: pageError, loading: pageLoading } = pages;
const { message: toastMessage } = toast;

onMounted(async () => {
  await pages.load();
  emit("loaded");
});

defineExpose({ closePlayer: playback.close, pageLoading, player });
</script>

<template>
  <template v-if="visible">
    <EmbeddedPlayer
      v-if="player"
      :url="player.url"
      :origin="player.origin"
      :revision="player.renewals"
      :television="televisionEnabled()"
      :autoplay-seconds="autoplay?.seconds"
      @player-event="playback.onPlayerEvent"
      @play-next="playback.playNext"
      @cancel-autoplay="playback.cancelAutoplay"
    />

    <div v-show="!player" class="app-shell">
      <AppShellHeader
        :user="user"
        :impersonating="impersonating"
        :path="route.path"
        @logout="emit('logout')"
        @stop-impersonation="emit('stopImpersonation')"
      />

      <PageError v-if="pageError" :message="pageError" @retry="pages.load" />
      <PageLoader v-if="pageLoading" />

      <main v-else class="main-view">
        <RouterView />
      </main>

      <nav class="mobile-nav" :aria-label="t('primaryNavigation')">
        <RouterLink :class="{ active: route.path === '/' }" to="/"
          ><AppIcon name="compass" /><span>{{ t("explore") }}</span></RouterLink
        ><RouterLink
          :class="{ active: route.path.startsWith('/lists') }"
          to="/lists"
          ><AppIcon name="list" /><span>{{ t("lists") }}</span></RouterLink
        ><RouterLink
          :class="{ active: route.path === '/recommendations' }"
          to="/recommendations"
          ><AppIcon name="sparkles" /><span>{{
            t("recommendations")
          }}</span></RouterLink
        >
      </nav>

      <ListEditorDialog />

      <TorrentSearchModal
        v-if="torrentSearch"
        :item="torrentSearch.item"
        :kind="torrentSearch.kind"
        :categories="availability.categories"
        @close="torrents.closeSearch"
        @accepted="torrents.refresh($event.item, $event.kind)"
        @notice="toast.flash"
      />
    </div>

    <!-- Outside the shell, which is hidden while something is playing. -->
    <div v-if="toastMessage" class="toast" role="status">
      {{ toastMessage }}
    </div>
  </template>
</template>
