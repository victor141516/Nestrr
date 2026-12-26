<script setup lang="ts">
import { computed } from "vue";
import MediaGrid from "../cards/MediaGrid.vue";
import { t } from "../shared/i18n";
import { injectRequired } from "../shared/inject";
import AppIcon from "../shared/ui/AppIcon.vue";
import { detailKey } from "./detailStore";
import type { MediaDetail } from "./mediaDetail";

const props = defineProps<{ detail: MediaDetail }>();
const { recommendations } = injectRequired(detailKey);
const parts = computed(() =>
  props.detail.parts?.map((item) => ({ ...item, media_type: "movie" })),
);
</script>

<template>
  <section v-if="detail.belongs_to_collection" class="section-block">
    <h2>{{ t("collection") }}</h2>
    <RouterLink
      class="collection-card"
      :to="`/collection/${detail.belongs_to_collection.id}`"
    >
      <AppIcon name="sparkles" />{{ detail.belongs_to_collection.name
      }}<AppIcon name="chevronRight" />
    </RouterLink>
  </section>
  <section v-if="parts" class="section-block">
    <h2>{{ t("titles") }}</h2>
    <MediaGrid :items="parts" />
  </section>
  <section v-if="recommendations.length" class="section-block">
    <h2>{{ t("related") }}</h2>
    <MediaGrid :items="recommendations" />
  </section>
</template>
