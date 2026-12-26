<script setup lang="ts">
import AppIcon from "../../shared/ui/AppIcon.vue";
import { t } from "../../shared/i18n";

defineProps<{
  needsBootstrap: boolean;
  busy: boolean;
  error: string;
}>();

const emit = defineEmits<{
  authenticate: [mode: "login" | "bootstrap", event: Event];
}>();
</script>

<template>
  <main class="auth-shell">
    <form
      class="auth-card"
      :aria-busy="busy"
      @submit.prevent="
        emit('authenticate', needsBootstrap ? 'bootstrap' : 'login', $event)
      "
    >
      <div class="brand brand-large">
        <span><AppIcon name="sparkles" /></span>Nestrr
      </div>
      <h2>
        {{ t(needsBootstrap ? "createAdmin" : "signIn") }}
      </h2>
      <p v-if="needsBootstrap" class="notice warning">
        <AppIcon name="alert" />{{ t("bootstrapWarning") }}
      </p>
      <label
        >{{ t("username")
        }}<input
          name="username"
          autocomplete="username"
          required
          minlength="2"
          maxlength="40" /></label
      ><label
        >{{ t("password")
        }}<input
          name="password"
          type="password"
          :autocomplete="needsBootstrap ? 'new-password' : 'current-password'"
          required
          minlength="10"
      /></label>
      <p v-if="error" class="inline-message error" role="alert">
        ! {{ error }}
      </p>
      <button class="primary full" :disabled="busy">
        <span v-if="busy" class="mini-spinner" />{{
          t(busy ? "working" : needsBootstrap ? "createAdmin" : "signIn")
        }}
      </button>
    </form>
  </main>
</template>
