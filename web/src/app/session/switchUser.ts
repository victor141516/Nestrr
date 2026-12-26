import type { Router } from "vue-router";
import { acceptTokens, type TokenPayload } from "../../shared/api/session";

/**
 * Continues as another user on the home page. The route goes first so that the
 * next user's shell never loads the page the previous one was on.
 */
export async function switchUser(router: Router, payload: TokenPayload) {
  await router.push("/");
  acceptTokens(payload);
}
