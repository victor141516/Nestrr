<script setup lang="ts">
import { t } from "../../shared/i18n";
import AppDialog from "../../shared/ui/AppDialog.vue";
import AppIcon from "../../shared/ui/AppIcon.vue";

defineEmits<{ close: []; confirm: [] }>();
</script>

<template>
  <AppDialog
    panel-class="confirm-dialog"
    labelledby="confirm-metadata-title"
    describedby="confirm-metadata-description"
    role="alertdialog"
    @close="$emit('close')"
  >
    <button class="close" @click="$emit('close')">
      <AppIcon name="x" /></button
    ><span class="dialog-icon danger"><AppIcon name="alert" /></span>
    <h2 id="confirm-metadata-title">
      {{ t("confirmMetadataDelete") }}
    </h2>
    <p id="confirm-metadata-description">
      {{ t("confirmMetadataHelp") }}
    </p>
    <div class="dialog-actions">
      <button data-dialog-initial-focus @click="$emit('close')">
        {{ t("cancel") }}</button
      ><button class="danger-fill" @click="$emit('confirm')">
        <AppIcon name="trash" />{{ t("clear") }}
      </button>
    </div>
  </AppDialog>
</template>
