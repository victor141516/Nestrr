import { inject, type InjectionKey } from "vue";

/** Injects a dependency the application always provides above its views. */
export function injectRequired<T>(key: InjectionKey<T>): T {
  const value = inject(key);
  if (value === undefined)
    throw new Error(`Missing provider: ${key.description}`);
  return value;
}
