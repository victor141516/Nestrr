import type { Router } from "vue-router";
import { acceptTokens, type TokenPayload } from "../../shared/api/session";

/**
 * Continues as another user on the home page. The user changes in the same
 * tick as the route, before Vue reacts to either: the previous user's shell
 * does not load the home page, and the next one does not load this page.
 */
export async function switchUser(router: Router, payload: TokenPayload) {
  const stop = router.afterEach(() => {
    stop();
    acceptTokens(payload);
  });
  await router.push("/");
}
