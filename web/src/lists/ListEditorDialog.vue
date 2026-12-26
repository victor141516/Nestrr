<script setup lang="ts">
import { injectRequired } from "../shared/inject";
import { t } from "../shared/i18n";
import AppDialog from "../shared/ui/AppDialog.vue";
import AppIcon from "../shared/ui/AppIcon.vue";
import { listEditorKey } from "./listEditor";

const { close, edit, save } = injectRequired(listEditorKey);
</script>

<template>
  <AppDialog
    v-if="edit"
    panel-class="confirm-dialog list-editor-dialog"
    labelledby="list-editor-title"
    @close="close"
  >
    <form class="dialog-form" @submit.prevent="save">
      <button
        type="button"
        class="close"
        :aria-label="t('close')"
        @click="close"
      >
        <AppIcon name="x" />
      </button>
      <span :class="['dialog-icon', { danger: edit.mode === 'delete' }]"
        ><AppIcon :name="edit.mode === 'delete' ? 'trash' : 'list'"
      /></span>
      <h2 id="list-editor-title">
        {{
          edit.mode === "create"
            ? t("newList")
            : edit.mode === "rename"
              ? t("renameList")
              : t("deleteList")
        }}
      </h2>
      <p v-if="edit.mode === 'delete'">
        {{ t("deleteListHelp") }} <b>{{ edit.list.name }}</b>
      </p>
      <label v-else
        >{{ t("listName") }}
        <input v-model="edit.name" maxlength="60" required autofocus />
      </label>
      <div class="dialog-actions">
        <button type="button" @click="close">
          {{ t("cancel") }}
        </button>
        <button
          :class="edit.mode === 'delete' ? 'danger' : 'primary'"
          :disabled="edit.mode !== 'delete' && !edit.name.trim()"
        >
          {{ edit.mode === "delete" ? t("delete") : t("save") }}
        </button>
      </div>
    </form>
  </AppDialog>
</template>
