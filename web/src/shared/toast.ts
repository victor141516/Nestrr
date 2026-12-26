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

  /** Makes an action safe to call from a template: a failure is shown. */
  function guard<A extends unknown[]>(
    action: (...args: A) => Promise<unknown>,
  ): (...args: A) => Promise<void> {
    return async (...args) => {
      try {
        await action(...args);
      } catch (reason) {
        flash(errorMessage(reason));
      }
    };
  }

  return { message: shallowReadonly(message), flash, guard };
}

export type Toast = ReturnType<typeof createToast>;
export const toastKey: InjectionKey<Toast> = Symbol("toast");
