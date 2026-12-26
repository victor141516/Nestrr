import { computed, shallowRef, watch } from "vue";
import { useRoute, useRouter } from "vue-router";
import type { MediaSummary } from "../media/types";
import { api } from "../shared/api/http";
import { errorMessage } from "../shared/errorMessage";
import { useLatestRequest } from "../shared/useLatestRequest";
import {
  mediaTypeFromQuery,
  mediaTypeQueryValue,
  type CatalogMediaType,
} from "../media/mediaType";

export function useRecommendations() {
  const route = useRoute();
  const router = useRouter();
  const mediaType = computed(() => mediaTypeFromQuery(route.query.type));
  const items = shallowRef<MediaSummary[]>([]);
  const loading = shallowRef(false);
  const error = shallowRef("");
  const requests = useLatestRequest();

  async function load(): Promise<void> {
    const { isLatest, signal } = requests.begin();
    loading.value = true;
    error.value = "";
    try {
      const response = await api<{ results: MediaSummary[] }>(
        `/recommendations?kind=${mediaType.value}&limit=40`,
        { signal },
      );
      if (isLatest()) items.value = response.results;
    } catch (reason) {
      if (isLatest()) error.value = errorMessage(reason);
    } finally {
      if (isLatest()) loading.value = false;
    }
  }

  async function selectMediaType(value: CatalogMediaType) {
    await router.push({
      query: { ...route.query, type: mediaTypeQueryValue(value) },
    });
  }

  watch(mediaType, () => void load(), { immediate: true });

  return { error, items, load, loading, mediaType, selectMediaType };
}
