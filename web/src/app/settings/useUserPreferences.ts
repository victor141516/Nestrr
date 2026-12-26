import { computed, shallowRef } from "vue";
import { api } from "../../shared/api/http";
import { session, type User } from "../../shared/api/session";
import { t } from "../../shared/i18n";
import {
  applyAccentColor,
  normalizeAccentColor,
  readThemePreference,
  saveThemePreference,
  type ThemePreference,
} from "../../shared/theme";
import type { Toast } from "../../shared/toast";

export function useUserPreferences(toast: Toast) {
  const themePreference = shallowRef<ThemePreference>(readThemePreference());
  /** The color being saved, shown before the server confirms it. */
  const pendingAccent = shallowRef("");
  const accentSaving = computed(() => Boolean(pendingAccent.value));
  const accentColor = computed(
    () =>
      pendingAccent.value || normalizeAccentColor(session.user?.accentColor),
  );

  const save = (settings: Partial<Pick<User, "language" | "accentColor">>) =>
    api<User>("/me/settings", {
      method: "PATCH",
      body: JSON.stringify(settings),
    });

  /** A new language reloads the application, which is keyed by it. */
  async function saveSettings(form: HTMLFormElement) {
    const language = String(new FormData(form).get("language"));
    session.user = await save({ language });
    toast.flash(t("save"));
  }

  function selectTheme(preference: ThemePreference) {
    themePreference.value = preference;
    saveThemePreference(preference);
  }

  async function selectAccentColor(color: string) {
    if (accentSaving.value || session.user?.accentColor === color) return;
    pendingAccent.value = color;
    applyAccentColor(color);
    try {
      session.user = await save({ accentColor: color });
      toast.flash(t("save"));
    } catch (reason) {
      applyAccentColor(session.user?.accentColor);
      throw reason;
    } finally {
      pendingAccent.value = "";
    }
  }

  return {
    accentColor,
    accentSaving,
    saveSettings: toast.guard(saveSettings),
    selectAccentColor: toast.guard(selectAccentColor),
    selectTheme,
    themePreference,
  };
}
