<script setup lang="ts">
import { t } from "../i18n";

defineProps<{ message: string }>();
defineEmits<{ retry: [] }>();
</script>

<template>
  <p class="global-error" role="alert">
    {{ message }} <button @click="$emit('retry')">{{ t("retry") }}</button>
  </p>
</template>
