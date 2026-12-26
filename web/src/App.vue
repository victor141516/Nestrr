<script setup lang="ts">
import {
  computed,
  onBeforeUnmount,
  onMounted,
  provide,
  shallowRef,
  useTemplateRef,
  watch,
  watchEffect,
} from "vue";
import AuthenticatedShell from "./app/AuthenticatedShell.vue";
import AuthView from "./app/session/AuthView.vue";
import { useSessionBootstrap } from "./app/session/useSessionBootstrap";
import { session } from "./shared/api/session";
import { rottenTomatoesKey } from "./shared/features";
import { t } from "./shared/i18n";
import { injectRequired } from "./shared/inject";
import { applyAccentColor, listenForSystemTheme } from "./shared/theme";
import { toastKey } from "./shared/toast";
import AppIcon from "./shared/ui/AppIcon.vue";
import { useTelevisionNavigation } from "./television/useTelevisionNavigation";

const {
  authenticate,
  busy,
  error,
  initialized,
  logout,
  needsBootstrap,
  rottenTomatoesEnabled,
  stopImpersonation,
} = useSessionBootstrap(injectRequired(toastKey));
provide(rottenTomatoesKey, rottenTomatoesEnabled);

/** Until there is something to show: the sign-in form or the first page. */
const booting = shallowRef(true);
watchEffect(() => {
  if (initialized.value && !session.user) booting.value = false;
});

const shell = useTemplateRef("shell");
/** Everything a user loaded is discarded with the user, or their language. */
const shellKey = computed(
  () => session.user && `${session.user.id}:${session.user.language}`,
);
useTelevisionNavigation({
  player: () => shell.value?.player,
  closePlayer: () => shell.value?.closePlayer(),
  screen: () => shellKey.value,
  settling: () => booting.value || Boolean(shell.value?.pageLoading),
});

watch(
  () => session.user?.accentColor,
  (color) => applyAccentColor(color),
  { immediate: true },
);
let stopSystemTheme: undefined | (() => void);
onMounted(() => (stopSystemTheme = listenForSystemTheme()));
onBeforeUnmount(() => stopSystemTheme?.());
</script>

<template>
  <div v-if="booting" class="boot-screen" aria-busy="true">
    <div class="brand brand-large">
      <span><AppIcon name="sparkles" /></span>Nestrr
    </div>
    <span class="spinner" />
    <p>{{ t("checking") }}</p>
  </div>

  <AuthView
    v-else-if="!session.user"
    :needs-bootstrap="needsBootstrap"
    :busy="busy"
    :error="error"
    @authenticate="authenticate"
  />

  <AuthenticatedShell
    v-if="session.user"
    ref="shell"
    :key="shellKey!"
    :user="session.user"
    :impersonating="session.impersonating"
    :visible="!booting"
    @loaded="booting = false"
    @logout="logout"
    @stop-impersonation="stopImpersonation"
  />
</template>
