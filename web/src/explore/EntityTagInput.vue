<script setup lang="ts">
import { computed } from "vue";
import AutocompleteTagInput from "./AutocompleteTagInput.vue";
import { entityCatalogs, type EntityKind } from "./entityCatalog";
import type { FilterOption } from "./movieFilters";

const props = defineProps<{
  id: string;
  kind: EntityKind;
  label: string;
  placeholder: string;
}>();
const model = defineModel<FilterOption[]>({ required: true });
const catalog = computed(() => entityCatalogs[props.kind]);
</script>

<template>
  <AutocompleteTagInput
    :id="id"
    v-model="model"
    :label="label"
    :placeholder="placeholder"
    :search="catalog.suggest"
    :resolve="catalog.resolve"
    :dropdown-class="`nestrr-${kind}-suggestions`"
  />
</template>
