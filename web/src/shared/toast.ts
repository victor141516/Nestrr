import { shallowReadonly, shallowRef, type InjectionKey } from "vue";
import { errorMessage } from "./errorMessage";

const visibleMs = 3_000;

export function createToast() {
  const message = shallowRef("");
  let timer: number | undefined;

  function flash(text: string) {
    window.clearTimeout(timer);
    message.value = text;
    timer = window.setTimeout(() => (message.value = ""), visibleMs);
  }

  return { message: shallowReadonly(message), flash };
}

/**
 * The application's error handler. Vue passes it whatever a template handler,
 * a hook or a watcher throws or rejects with, so an action called from a
 * template just throws. Work that Vue does not wait for, such as a timer or a
 * detached promise, has to report its own failures.
 */
export const reportErrors = (toast: Toast) => (reason: unknown) => {
  console.error(reason);
  toast.flash(errorMessage(reason));
};

export type Toast = ReturnType<typeof createToast>;
export const toastKey: InjectionKey<Toast> = Symbol("toast");
