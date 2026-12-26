import { accessTokenNeedsRefresh, refresh, session } from "./session";

export class ApiError extends Error {
  constructor(
    message: string,
    readonly status: number,
    readonly code?: string,
  ) {
    super(message);
    this.name = "ApiError";
  }
}

async function apiError(response: Response) {
  const body = await response.json().catch(() => null);
  return new ApiError(
    body?.error?.message ?? `HTTP ${response.status}`,
    response.status,
    body?.error?.code,
  );
}

/**
 * The only authenticated request path: renews a token that is about to expire,
 * retries once after a 401 and turns every other failure into an ApiError.
 * The /auth endpoints manage the session themselves and are never retried.
 */
export async function authorizedFetch(
  path: string,
  init: RequestInit = {},
): Promise<Response> {
  const renewable = !path.startsWith("/auth/");
  if (renewable && session.user && accessTokenNeedsRefresh()) await refresh();
  const send = () => {
    const headers = new Headers(init.headers);
    if (init.body && !headers.has("Content-Type"))
      headers.set("Content-Type", "application/json");
    if (session.accessToken)
      headers.set("Authorization", `Bearer ${session.accessToken}`);
    return fetch(`/api/v1${path}`, {
      ...init,
      headers,
      credentials: "same-origin",
    });
  };
  let response = await send();
  if (response.status === 401 && renewable && (await refresh()))
    response = await send();
  if (!response.ok) throw await apiError(response);
  return response;
}

export async function api<T = unknown>(
  path: string,
  init?: RequestInit,
): Promise<T> {
  const response = await authorizedFetch(path, init);
  if (response.status === 204) return undefined as T;
  return response.json();
}
