import { afterEach, describe, expect, it, vi } from "vitest";
import { api, ApiError } from "./http";
import { acceptTokens, clearSession, session } from "./session";

const user = {
  id: 1,
  username: "viewer",
  isAdmin: false,
  language: "en-US",
  accentColor: "",
};
const json = (body: unknown, status = 200) =>
  new Response(JSON.stringify(body), { status });

function stubFetch(
  answer: (path: string, headers: Headers) => Response,
): [string, Headers][] {
  const calls: [string, Headers][] = [];
  vi.stubGlobal("fetch", async (path: string, init: RequestInit) => {
    const headers = new Headers(init.headers);
    calls.push([path, headers]);
    return answer(path, headers);
  });
  return calls;
}

afterEach(() => {
  clearSession();
  vi.unstubAllGlobals();
});

describe("api", () => {
  it("sends the token, and a JSON content type only with a body", async () => {
    acceptTokens({ accessToken: "token", expiresIn: 7200, user });
    const calls = stubFetch(() => json({}));
    await api("/lists");
    await api("/lists", { method: "POST", body: "{}" });
    expect(calls.map(([, headers]) => Object.fromEntries(headers))).toEqual([
      { authorization: "Bearer token" },
      { authorization: "Bearer token", "content-type": "application/json" },
    ]);
  });

  it("renews a token about to expire before using it", async () => {
    acceptTokens({ accessToken: "old", expiresIn: 30, user });
    const calls = stubFetch((path) =>
      path.endsWith("/auth/refresh")
        ? json({ accessToken: "new", expiresIn: 7200, user })
        : json({}),
    );
    await api("/lists");
    expect(calls.map(([path]) => path)).toEqual([
      "/api/v1/auth/refresh",
      "/api/v1/lists",
    ]);
    expect(calls[1]![1].get("Authorization")).toBe("Bearer new");
  });

  it("retries once after a 401 and then gives up", async () => {
    acceptTokens({ accessToken: "old", expiresIn: 7200, user });
    const calls = stubFetch((path) =>
      path.endsWith("/auth/refresh")
        ? json({ accessToken: "new", expiresIn: 7200, user })
        : json({ error: { message: "Signed out", code: "expired" } }, 401),
    );
    const failure = await api("/lists").catch((reason) => reason);
    expect(failure).toBeInstanceOf(ApiError);
    expect(failure).toMatchObject({
      message: "Signed out",
      status: 401,
      code: "expired",
    });
    expect(calls).toHaveLength(3);
  });

  it("never renews the session for the authentication endpoints", async () => {
    const calls = stubFetch(() => new Response("", { status: 401 }));
    await expect(api("/auth/login", { method: "POST" })).rejects.toThrow(
      "HTTP 401",
    );
    expect(calls).toHaveLength(1);
    expect(session.user).toBeNull();
  });

  it("answers an empty response with undefined", async () => {
    stubFetch(() => new Response(null, { status: 204 }));
    await expect(api("/lists/1")).resolves.toBeUndefined();
  });
});
