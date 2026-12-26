import { session } from "../api/session";
import { en } from "./en";
import { es } from "./es";

export type TranslationKey = keyof typeof en;

export function tr(language: string | undefined, key: TranslationKey) {
  return (language?.toLowerCase().startsWith("es") ? es : en)[key];
}

/** Translates into the signed-in user's language; reactive to its changes. */
export function t(key: TranslationKey) {
  return tr(session.user?.language, key);
}
