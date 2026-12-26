import { onBeforeUnmount, onMounted } from "vue";

const thresholdPx = 900;

/** Loads more whenever the user scrolls close to the end of the page. */
export function useInfiniteScroll(
  loadMore: () => Promise<void>,
  canLoad: () => boolean,
) {
  function onScroll() {
    if (!canLoad()) return;
    const remaining =
      document.documentElement.scrollHeight -
      window.scrollY -
      window.innerHeight;
    if (remaining < thresholdPx) void loadMore();
  }

  onMounted(() =>
    window.addEventListener("scroll", onScroll, { passive: true }),
  );
  onBeforeUnmount(() => window.removeEventListener("scroll", onScroll));
}
