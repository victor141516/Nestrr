<script setup lang="ts">
import { computed } from "vue";
import { listsKey } from "../lists/listsStore";
import type { Episode } from "../media/types";
import { progressKey } from "../progress/progressStore";
import { t } from "../shared/i18n";
import { injectRequired } from "../shared/inject";
import { toastKey } from "../shared/toast";
import AppIcon from "../shared/ui/AppIcon.vue";
import { detailKey } from "./detailStore";
import EpisodeRow from "./EpisodeRow.vue";
import type { MediaDetail } from "./mediaDetail";
import type { SeasonView } from "./useSeasons";

defineProps<{ detail: MediaDetail }>();
const { loadEpisodes, seasons, summary, toggle } =
  injectRequired(detailKey).seasons;
const progress = injectRequired(progressKey);
const lists = injectRequired(listsKey);
const { flash } = injectRequired(toastKey);

const stateIcons = {
  complete: "checked",
  partial: "status",
  checking: "loader",
  none: "download",
};
const rows = computed(() =>
  seasons.value.map((view) => ({ view, summary: summary(view) })),
);

function stateLabel({
  view,
  summary: { state, available },
}: (typeof rows.value)[number]) {
  if (state === "partial")
    return `${available}/${view.episodes.length} ${t("available")}`;
  return t(state === "none" ? "unavailable" : state);
}

// Finishing a show also moves it between the system lists.
async function setEpisodeWatched(episode: Episode, watched: boolean) {
  await progress.setEpisodeWatched(episode, watched);
  await lists.load();
  flash(t(watched ? "markedWatched" : "markedUnwatched"));
}

async function setSeasonWatched(view: SeasonView) {
  await loadEpisodes(view);
  if (!view.episodes.length) return;
  await progress.setEpisodesWatched(view.episodes);
  await lists.load();
  flash(t("seasonMarkedWatched"));
}
</script>

<template>
  <section v-if="detail.seasons" class="season-section">
    <div class="section-heading">
      <h2>{{ t("seasons") }}</h2>
    </div>
    <details
      v-for="row in rows"
      :key="row.view.season.id"
      :open="row.view.open"
      @toggle="
        toggle(row.view, ($event.currentTarget as HTMLDetailsElement).open)
      "
    >
      <summary>
        <div>
          <h3>{{ row.view.season.name }}</h3>
          <p>
            {{ row.view.season.episode_count }} {{ t("episodes") }} ·
            {{ row.view.season.air_date?.slice(0, 4) }}
          </p>
        </div>
        <div class="season-summary-meta">
          <span
            v-if="row.view.loaded"
            :class="['state-pill', row.summary.state]"
            :title="stateLabel(row)"
          >
            <AppIcon :name="stateIcons[row.summary.state]" :size="15" />
            <span>{{ stateLabel(row) }}</span>
          </span>
          <AppIcon name="chevronDown" class="season-chevron" :size="19" />
        </div>
      </summary>
      <template v-if="row.view.open">
        <div class="season-actions">
          <button
            class="secondary"
            :disabled="row.view.loading"
            @click="setSeasonWatched(row.view)"
          >
            <AppIcon name="checks" />{{ t("markSeasonWatched") }}
          </button>
        </div>
        <div
          v-if="row.view.loading"
          class="season-inline-state"
          aria-busy="true"
        >
          <AppIcon name="loader" />{{ t("loading") }}
        </div>
        <div
          v-else-if="row.view.error"
          class="season-inline-state error"
          role="alert"
        >
          <span>{{ row.view.error }}</span>
          <button class="secondary" @click="loadEpisodes(row.view)">
            {{ t("retry") }}
          </button>
        </div>
        <div v-else-if="row.view.loaded" class="episodes">
          <EpisodeRow
            v-for="episode in row.view.episodes"
            :key="episode.id"
            :episode="episode"
            :show="detail"
            @set-watched="setEpisodeWatched(episode, $event)"
          />
        </div>
      </template>
    </details>
  </section>
</template>
