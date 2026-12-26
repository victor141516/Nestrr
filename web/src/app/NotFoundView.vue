<script setup lang="ts">
import { t } from "../shared/i18n";
import AppIcon from "../shared/ui/AppIcon.vue";
</script>

<template>
  <section class="content page not-found">
    <span>404</span>
    <h1>{{ t("pageNotFound") }}</h1>
    <p>{{ t("pageNotFoundHelp") }}</p>
    <RouterLink class="primary" to="/"
      ><AppIcon name="compass" />{{ t("explore") }}</RouterLink
    >
  </section>
</template>
