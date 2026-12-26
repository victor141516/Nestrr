import { onScopeDispose } from "vue";

export type LatestRequest = {
  signal: AbortSignal;
  isLatest: () => boolean;
};

/**
 * Coordinates async work whose results are only valid for the most recent
 * invocation. Beginning a request, invalidating, or disposing the owning Vue
 * scope aborts the previous one.
 */
export function useLatestRequest() {
  let controller: AbortController | null = null;

  function invalidate() {
    controller?.abort();
    controller = null;
  }

  function begin(): LatestRequest {
    invalidate();
    const current = new AbortController();
    controller = current;
    return {
      signal: current.signal,
      isLatest: () => controller === current,
    };
  }

  onScopeDispose(invalidate);

  return { begin, invalidate };
}
