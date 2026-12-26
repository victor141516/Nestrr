import { onBeforeUnmount, onMounted, shallowRef } from "vue";
import { useRouter } from "vue-router";
import { api } from "../../shared/api/http";
import {
  acceptTokens,
  clearSession,
  refresh,
  startSessionRefresh,
  type TokenPayload,
} from "../../shared/api/session";
import { errorMessage } from "../../shared/errorMessage";
import type { Toast } from "../../shared/toast";
import { switchUser } from "./switchUser";

/** Restores the session when the application starts, and ends it. */
export function useSessionBootstrap(toast: Toast) {
  const router = useRouter();
  /** Whether it is known if there is a session to restore. */
  const initialized = shallowRef(false);
  const needsBootstrap = shallowRef(false);
  const rottenTomatoesEnabled = shallowRef(false);
  const error = shallowRef("");
  const busy = shallowRef(false);

  async function initialize() {
    try {
      const response = await fetch("/api/v1/setup");
      if (!response.ok) throw new Error(`HTTP ${response.status}`);
      const setup = await response.json();
      needsBootstrap.value = setup.needsBootstrap;
      rottenTomatoesEnabled.value = Boolean(setup.rottenTomatoesEnabled);
      if (!needsBootstrap.value) await refresh();
    } catch (reason) {
      error.value = errorMessage(reason);
    } finally {
      initialized.value = true;
    }
  }

  async function authenticate(mode: "login" | "bootstrap", event: Event) {
    busy.value = true;
    error.value = "";
    const form = new FormData(event.target as HTMLFormElement);
    try {
      const payload = await api<TokenPayload>(`/auth/${mode}`, {
        method: "POST",
        body: JSON.stringify({
          username: form.get("username"),
          password: form.get("password"),
          language: navigator.language,
        }),
      });
      acceptTokens(payload);
      needsBootstrap.value = false;
    } catch (reason) {
      error.value = errorMessage(reason);
    } finally {
      busy.value = false;
    }
  }

  async function logout() {
    await api("/auth/logout", { method: "POST" }).catch(() => {});
    clearSession();
    await router.push("/");
  }

  const stopImpersonation = toast.guard(async () => {
    await switchUser(
      router,
      await api<TokenPayload>("/admin/impersonation/stop", { method: "POST" }),
    );
  });

  let stopSessionRefresh: undefined | (() => void);
  onMounted(() => {
    stopSessionRefresh = startSessionRefresh();
    void initialize();
  });
  onBeforeUnmount(() => stopSessionRefresh?.());

  return {
    authenticate,
    busy,
    error,
    initialized,
    logout,
    needsBootstrap,
    rottenTomatoesEnabled,
    stopImpersonation,
  };
}
