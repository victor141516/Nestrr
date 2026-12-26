import { t, type TranslationKey } from "./i18n";

export function errorMessage(
  reason: unknown,
  fallback: TranslationKey = "requestFailed",
) {
  return reason instanceof Error && reason.message
    ? reason.message
    : t(fallback);
}
