import { reactive } from "vue";

export type User = {
  id: number;
  username: string;
  isAdmin: boolean;
  language: string;
  accentColor: string;
};

export type TokenPayload = {
  accessToken: string;
  expiresIn: number;
  user: User;
  impersonating?: boolean;
};

export const session = reactive<{
  accessToken: string;
  accessTokenExpiresAt: number;
  user: User | null;
  impersonating: boolean;
}>({
  accessToken: "",
  accessTokenExpiresAt: 0,
  user: null,
  impersonating: false,
});

const refreshSkewMs = 60_000;
const refreshRetryMs = 30_000;
let refreshInFlight: Promise<boolean> | null = null;
let proactiveRefreshTimer: number | undefined;
let refreshLifecycleActive = false;
let sessionRevision = 0;

export function accessTokenNeedsRefresh(now = Date.now()) {
  return (
    !session.accessToken ||
    !session.accessTokenExpiresAt ||
    session.accessTokenExpiresAt - now <= refreshSkewMs
  );
}

function clearRefreshTimer() {
  if (proactiveRefreshTimer !== undefined)
    window.clearTimeout(proactiveRefreshTimer);
  proactiveRefreshTimer = undefined;
}

function scheduleProactiveRefresh(delayOverride?: number) {
  clearRefreshTimer();
  if (
    !refreshLifecycleActive ||
    !session.user ||
    document.visibilityState !== "visible"
  )
    return;
  const delay =
    delayOverride ??
    Math.max(0, session.accessTokenExpiresAt - Date.now() - refreshSkewMs);
  proactiveRefreshTimer = window.setTimeout(async () => {
    proactiveRefreshTimer = undefined;
    if (document.visibilityState !== "visible") return;
    if (!(await refresh()) && session.user)
      scheduleProactiveRefresh(refreshRetryMs);
  }, delay);
}

export function clearSession() {
  sessionRevision += 1;
  clearRefreshTimer();
  session.accessToken = "";
  session.accessTokenExpiresAt = 0;
  session.user = null;
  session.impersonating = false;
}

function applyTokens(payload: TokenPayload) {
  session.accessToken = payload.accessToken;
  session.accessTokenExpiresAt =
    Date.now() + Math.max(0, Number(payload.expiresIn) || 0) * 1000;
  session.user = payload.user;
  session.impersonating = Boolean(payload.impersonating);
  scheduleProactiveRefresh();
}

export function acceptTokens(payload: TokenPayload) {
  sessionRevision += 1;
  applyTokens(payload);
}

function requestRefresh() {
  return fetch("/api/v1/auth/refresh", {
    method: "POST",
    credentials: "same-origin",
    headers: { "Content-Type": "application/json" },
    body: "{}",
  });
}

/** Another tab rotated the cookie first; the browser already holds its successor. */
async function wasSuperseded(response: Response) {
  if (response.status !== 409) return false;
  const body = await response.json().catch(() => null);
  return body?.error?.code === "refresh_superseded";
}

export async function refresh() {
  if (refreshInFlight) return refreshInFlight;
  const revision = sessionRevision;
  refreshInFlight = (async () => {
    try {
      let response = await requestRefresh();
      if (await wasSuperseded(response)) {
        if (revision !== sessionRevision) return false;
        response = await requestRefresh();
      }
      if (!response.ok) {
        if (response.status === 401 || response.status === 403) clearSession();
        return false;
      }
      const payload = await response.json();
      if (revision !== sessionRevision) return false;
      applyTokens(payload);
      return true;
    } catch {
      return false;
    }
  })().finally(() => {
    refreshInFlight = null;
  });
  return refreshInFlight;
}

export function startSessionRefresh() {
  refreshLifecycleActive = true;
  const resume = () => {
    if (document.visibilityState !== "visible") {
      clearRefreshTimer();
    } else if (session.user && accessTokenNeedsRefresh()) {
      void refresh();
    } else {
      scheduleProactiveRefresh();
    }
  };
  document.addEventListener("visibilitychange", resume);
  window.addEventListener("focus", resume);
  scheduleProactiveRefresh();
  return () => {
    refreshLifecycleActive = false;
    clearRefreshTimer();
    document.removeEventListener("visibilitychange", resume);
    window.removeEventListener("focus", resume);
  };
}
