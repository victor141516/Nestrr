import { watch, type Ref } from "vue";

/** Closes a menu made with <details> on Escape or a press outside of it. */
export function useDismissibleDetails(
  root: Readonly<Ref<HTMLDetailsElement | null>>,
  onClose?: () => void,
) {
  function close({ restoreFocus = false } = {}) {
    if (!root.value?.open) return;
    root.value.open = false;
    onClose?.();
    if (restoreFocus) root.value.querySelector("summary")?.focus();
  }

  function onPointerDown(event: PointerEvent) {
    if (event.target instanceof Node && !root.value?.contains(event.target))
      close();
  }

  function onKeyDown(event: KeyboardEvent) {
    if (event.key === "Escape" && root.value?.open) {
      event.preventDefault();
      close({ restoreFocus: true });
    }
  }

  // A page may have hundreds of these menus: only an open one listens.
  watch(
    root,
    (details, _previous, onCleanup) => {
      if (!details) return;
      let listening = new AbortController();
      const onToggle = () => {
        listening.abort();
        if (!details.open) return;
        listening = new AbortController();
        const { signal } = listening;
        document.addEventListener("pointerdown", onPointerDown, { signal });
        document.addEventListener("keydown", onKeyDown, { signal });
      };
      details.addEventListener("toggle", onToggle);
      onCleanup(() => {
        details.removeEventListener("toggle", onToggle);
        listening.abort();
      });
    },
    { flush: "post", immediate: true },
  );

  return { close };
}
