<script setup lang="ts">
import MediaGrid from "../cards/MediaGrid.vue";
import { t } from "../shared/i18n";
import { injectRequired } from "../shared/inject";
import CollectionRail from "./CollectionRail.vue";
import { detailKey } from "./detailStore";
import type { MediaDetail } from "./mediaDetail";

defineProps<{ detail: MediaDetail }>();
const { kind, parts, recommendations } = injectRequired(detailKey);
</script>

<template>
  <CollectionRail
    v-if="detail.belongs_to_collection"
    :collection="detail.belongs_to_collection"
    :parts="parts"
  />
  <section v-if="kind === 'collection' && parts" class="section-block">
    <h2>{{ t("titles") }}</h2>
    <MediaGrid :items="parts" />
  </section>
  <section v-if="recommendations.length" class="section-block">
    <h2>{{ t("related") }}</h2>
    <MediaGrid :items="recommendations" />
  </section>
</template>
