<script setup lang="ts">
import { t } from "../i18n";
</script>

<template>
  <div class="page-loader" aria-busy="true">
    <span class="spinner" /><span>{{ t("loading") }}</span>
  </div>
</template>
