<script setup lang="ts">
import { injectRequired } from "../shared/inject";
import { detailKey } from "./detailStore";
import MediaDetailHero from "./MediaDetailHero.vue";
import RelatedMedia from "./RelatedMedia.vue";
import SeasonList from "./SeasonList.vue";

const { detail } = injectRequired(detailKey);
</script>

<template>
  <section v-if="detail" class="detail-page">
    <MediaDetailHero :detail="detail" />
    <div class="detail-body">
      <SeasonList :detail="detail" />
      <RelatedMedia :detail="detail" />
    </div>
  </section>
</template>
