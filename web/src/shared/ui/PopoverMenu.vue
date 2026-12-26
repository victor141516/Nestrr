<script setup lang="ts">
import { useTemplateRef } from "vue";
import { useDismissibleDetails } from "./useDismissibleDetails";

defineProps<{ label: string; active?: boolean }>();

const root = useTemplateRef<HTMLDetailsElement>("root");
const { close } = useDismissibleDetails(root);
</script>

<template>
  <details ref="root" class="popover-menu">
    <summary :class="{ active }" :aria-label="label" :title="label">
      <slot name="trigger" />
    </summary>
    <div class="popover-panel">
      <slot :close="close" />
    </div>
  </details>
</template>
