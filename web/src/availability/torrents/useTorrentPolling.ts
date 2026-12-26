import { onScopeDispose } from "vue";
import type { MediaInput } from "../../media/media";
import type { AvailabilityStore } from "../availabilityStore";

const intervalMs = 3_000;

/** Follows the downloads on screen while the tab is visible. */
export function useTorrentPolling(
  availability: AvailabilityStore,
  candidates: () => MediaInput[],
) {
  let checking = false;

  async function poll() {
    if (checking || document.hidden) return;
    const inputs = candidates();
    if (!inputs.length) return;
    checking = true;
    try {
      await availability.check(inputs);
    } catch (reason) {
      console.warn("Downloads could not be checked", reason);
    } finally {
      checking = false;
    }
  }

  const timer = window.setInterval(() => void poll(), intervalMs);
  onScopeDispose(() => window.clearInterval(timer));
}
