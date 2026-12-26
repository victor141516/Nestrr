<script setup lang="ts">
import { computed, ref } from "vue";
import AppIcon from "../shared/ui/AppIcon.vue";
import { t } from "../shared/i18n";
import {
  productionCountryLabel,
  type ProductionCountryOption,
} from "./productionCountries";

const props = defineProps<{
  modelValue: string[];
  options: ProductionCountryOption[];
}>();
const emit = defineEmits<{ "update:modelValue": [value: string[]] }>();
const open = ref(false);
const root = ref<HTMLElement | null>(null);
function toggle(value: string) {
  emit(
    "update:modelValue",
    props.modelValue.includes(value)
      ? props.modelValue.filter((item) => item !== value)
      : [...props.modelValue, value],
  );
}
function onFocusOut(event: FocusEvent) {
  if (!root.value?.contains(event.relatedTarget as Node | null))
    open.value = false;
}
const summary = computed(() => {
  if (!props.modelValue.length) return t("anyCountry");
  const selected = props.options
    .filter((option) => props.modelValue.includes(option.value))
    .map(productionCountryLabel);
  return selected.length <= 2
    ? selected.join(", ")
    : `${selected.slice(0, 2).join(", ")} +${selected.length - 2}`;
});
</script>

<template>
  <div
    ref="root"
    class="country-multiselect"
    @focusout="onFocusOut"
    @keydown.esc="open = false"
  >
    <button
      type="button"
      class="country-select-trigger"
      :aria-expanded="open"
      @click="open = !open"
    >
      <span>{{ summary }}</span
      ><AppIcon name="chevronDown" :size="16" />
    </button>
    <div
      v-if="open"
      class="country-select-menu"
      role="group"
      :aria-label="t('productionCountry')"
    >
      <button
        v-for="option in options"
        :key="option.id"
        type="button"
        :class="{ selected: modelValue.includes(option.value) }"
        :aria-pressed="modelValue.includes(option.value)"
        @click="toggle(option.value)"
      >
        <span class="custom-checkbox"
          ><AppIcon
            v-if="modelValue.includes(option.value)"
            name="check"
            :size="14" /></span
        ><span>{{ productionCountryLabel(option) }}</span>
      </button>
    </div>
  </div>
</template>
