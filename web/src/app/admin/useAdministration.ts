import { onScopeDispose, ref, shallowRef } from "vue";
import { useRouter } from "vue-router";
import { api } from "../../shared/api/http";
import type { TokenPayload, User } from "../../shared/api/session";
import { errorMessage } from "../../shared/errorMessage";
import { t } from "../../shared/i18n";
import type { Toast } from "../../shared/toast";
import { switchUser } from "../session/switchUser";

type WorkProgress = {
  total: number;
  done: number;
  found?: number;
  added?: number;
  failed: number;
};

export type RecommendationRunStatus = {
  state: "idle" | "running" | "completed" | "failed";
  usersScanned: number;
  signals: {
    genres: number;
    keywords: number;
    actors: number;
    directors: number;
    companies: number;
  };
  discovery: WorkProgress;
  hydration: WorkProgress;
  catalogCount: number;
  pending: number;
  lastError?: string;
};

export type AdminState = {
  config: { tmdbConfigured: boolean };
  counts: { metadata: number; image_assets: number; progress: number };
};

export type AdminActionType = "rename" | "reset" | "delete";

const catalogPath = "/admin/recommendations/catalog";
const pollIntervalMs = 1_000;

/** Owned by the administration page: nothing outlives it. */
export function useAdministration(toast: Toast) {
  const router = useRouter();
  const users = shallowRef<User[]>([]);
  const state = shallowRef<AdminState | null>(null);
  const recommendationRun = shallowRef<RecommendationRunStatus | null>(null);
  const action = ref<{
    type: AdminActionType;
    user: User;
    value: string;
  } | null>(null);
  const confirmingMetadata = shallowRef(false);
  const busy = shallowRef(false);
  const error = shallowRef("");
  let disposed = false;
  let pollTimer: number | undefined;

  function followRun(run: RecommendationRunStatus) {
    recommendationRun.value = run;
    window.clearTimeout(pollTimer);
    if (!disposed && run.state === "running")
      pollTimer = window.setTimeout(() => void poll(run), pollIntervalMs);
  }

  async function poll(last: RecommendationRunStatus) {
    // A missed poll says nothing about the run, so keep following it.
    followRun(
      await api<RecommendationRunStatus>(catalogPath).catch(() => last),
    );
  }

  async function fetchState() {
    const [userDocument, adminState, run] = await Promise.all([
      api<{ users: User[] }>("/admin/users"),
      api<AdminState>("/admin/state"),
      api<RecommendationRunStatus>(catalogPath),
    ]);
    users.value = userDocument.users;
    state.value = adminState;
    followRun(run);
  }

  async function load() {
    error.value = "";
    try {
      await fetchState();
    } catch (reason) {
      error.value = errorMessage(reason);
    }
  }

  async function runRecommendationCatalog() {
    followRun(
      await api<RecommendationRunStatus>(`${catalogPath}/run`, {
        method: "POST",
      }),
    );
  }

  async function clearMetadata() {
    await api("/admin/metadata", { method: "DELETE" });
    confirmingMetadata.value = false;
    await fetchState();
    toast.flash(t("clear"));
  }

  async function addUser(form: HTMLFormElement) {
    const fields = new FormData(form);
    await api("/admin/users", {
      method: "POST",
      body: JSON.stringify({
        username: fields.get("username"),
        password: fields.get("password"),
        language: fields.get("language"),
      }),
    });
    form.reset();
    await fetchState();
  }

  async function impersonate(id: number) {
    await switchUser(
      router,
      await api<TokenPayload>(`/admin/users/${id}/impersonate`, {
        method: "POST",
      }),
    );
  }

  function openAction(type: AdminActionType, user: User) {
    action.value = {
      type,
      user,
      value: type === "rename" ? user.username : "",
    };
  }

  async function confirmAction() {
    if (!action.value) return;
    const { type, user } = action.value;
    const value =
      type === "rename" ? action.value.value.trim() : action.value.value;
    const path = `/admin/users/${user.id}`;
    busy.value = true;
    try {
      if (type === "delete") await api(path, { method: "DELETE" });
      else if (type === "reset") {
        await api(`${path}/password`, {
          method: "PUT",
          body: JSON.stringify({ password: value }),
        });
        toast.flash(t("passwordReset"));
      } else if (value && value !== user.username)
        await api(path, {
          method: "PATCH",
          body: JSON.stringify({ username: value }),
        });
      action.value = null;
      await fetchState();
    } finally {
      busy.value = false;
    }
  }

  onScopeDispose(() => {
    disposed = true;
    window.clearTimeout(pollTimer);
  });
  void load();

  return {
    action,
    addUser: toast.guard(addUser),
    busy,
    clearMetadata: toast.guard(clearMetadata),
    confirmAction: toast.guard(confirmAction),
    confirmingMetadata,
    error,
    impersonate: toast.guard(impersonate),
    load,
    openAction,
    recommendationRun,
    runRecommendationCatalog: toast.guard(runRecommendationCatalog),
    state,
    users,
  };
}
