import type { InjectionKey, Ref } from "vue";

/** Whether the server can supply Rotten Tomatoes scores. */
export const rottenTomatoesKey: InjectionKey<Readonly<Ref<boolean>>> =
  Symbol("rotten tomatoes");
