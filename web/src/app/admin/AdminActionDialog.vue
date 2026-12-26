<script setup lang="ts">
import { t } from "../../shared/i18n";
import AppDialog from "../../shared/ui/AppDialog.vue";
import AppIcon from "../../shared/ui/AppIcon.vue";
import type { AdminActionType } from "./useAdministration";

defineProps<{ type: AdminActionType; username: string; busy: boolean }>();
defineEmits<{ close: []; confirm: [] }>();
const value = defineModel<string>({ required: true });

const minimumPassword = 10;
const presentation = {
  rename: { icon: "pencil", title: "rename" },
  reset: { icon: "refresh", title: "resetPassword" },
  delete: { icon: "alert", title: "delete" },
} as const;
</script>

<template>
  <AppDialog
    panel-class="confirm-dialog"
    labelledby="admin-action-title"
    @close="$emit('close')"
  >
    <button class="close" @click="$emit('close')">
      <AppIcon name="x" /></button
    ><span :class="['dialog-icon', type === 'delete' ? 'danger' : '']"
      ><AppIcon :name="presentation[type].icon"
    /></span>
    <h2 id="admin-action-title">
      {{ t(presentation[type].title) }} · {{ username }}
    </h2>
    <label v-if="type !== 'delete'"
      >{{ type === "rename" ? t("username") : t("temporaryPassword")
      }}<input
        v-model="value"
        :type="type === 'reset' ? 'password' : 'text'"
        :minlength="type === 'reset' ? minimumPassword : 2"
    /></label>
    <p v-if="type === 'reset'" class="inline-message warning">
      <AppIcon name="alert" />{{ t("sessionsRevoked") }}
    </p>
    <p v-if="type === 'delete'">{{ t("deleteUserHelp") }}</p>
    <div class="dialog-actions">
      <button data-dialog-initial-focus @click="$emit('close')">
        {{ t("cancel") }}</button
      ><button
        :class="type === 'delete' ? 'danger-fill' : 'primary'"
        :disabled="busy || (type === 'reset' && value.length < minimumPassword)"
        @click="$emit('confirm')"
      >
        {{ t("confirm") }}
      </button>
    </div>
  </AppDialog>
</template>
