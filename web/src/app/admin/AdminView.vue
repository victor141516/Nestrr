<script setup lang="ts">
import { computed } from "vue";
import { availabilityKey } from "../../availability/availabilityStore";
import { t } from "../../shared/i18n";
import { injectRequired } from "../../shared/inject";
import { toastKey } from "../../shared/toast";
import AppIcon from "../../shared/ui/AppIcon.vue";
import PageError from "../../shared/ui/PageError.vue";
import PageLoader from "../../shared/ui/PageLoader.vue";
import AdminActionDialog from "./AdminActionDialog.vue";
import ConfirmMetadataDialog from "./ConfirmMetadataDialog.vue";
import RecommendationCatalogPanel from "./RecommendationCatalogPanel.vue";
import { useAdministration } from "./useAdministration";

const {
  action,
  addUser,
  busy,
  clearMetadata,
  confirmAction,
  confirmingMetadata,
  error,
  impersonate,
  load,
  openAction,
  recommendationRun,
  runRecommendationCatalog,
  state,
  users,
} = useAdministration(injectRequired(toastKey));

const { integrations } = injectRequired(availabilityKey);
const services = computed(() => Object.entries(integrations));
const healthyServices = computed(
  () => services.value.filter(([, service]) => service.healthy).length,
);
const serviceName = (key: string) =>
  key === "qbittorrent" ? "qBittorrent" : key[0]?.toUpperCase() + key.slice(1);
</script>

<template>
  <PageError v-if="error" :message="error" @retry="load" />
  <PageLoader v-if="!state && !error" />
  <section v-if="state" class="content page admin-page">
    <h1>{{ t("admin") }}</h1>
    <form
      class="panel admin-add"
      @submit.prevent="addUser($event.currentTarget as HTMLFormElement)"
    >
      <h2>{{ t("addUser") }}</h2>
      <label
        >{{ t("username")
        }}<input name="username" required minlength="2" maxlength="40" /></label
      ><label
        >{{ t("temporaryPassword")
        }}<input
          name="password"
          required
          type="password"
          minlength="10" /></label
      ><label
        >{{ t("language")
        }}<select name="language">
          <option value="en-US">English</option>
          <option value="es-ES">Español</option>
        </select></label
      ><button class="primary">
        <AppIcon name="plus" />{{ t("addUser") }}
      </button>
    </form>
    <section class="panel users-panel">
      <h2>{{ t("users") }}</h2>
      <article v-for="u in users" :key="u.id" class="user-row">
        <div class="avatar large">{{ u.username[0]?.toUpperCase() }}</div>
        <div class="user-copy">
          <b>{{ u.username }}</b
          ><small
            >{{ u.isAdmin ? t("administrator") : t("member") }} ·
            {{ u.language }}</small
          >
        </div>
        <span v-if="u.isAdmin" class="admin-badge">ADMIN</span>
        <div class="user-actions">
          <button @click="openAction('rename', u)">
            <AppIcon name="pencil" /><span>{{ t("rename") }}</span></button
          ><button @click="openAction('reset', u)">
            <AppIcon name="refresh" /><span>{{
              t("resetPassword")
            }}</span></button
          ><button v-if="!u.isAdmin" @click="impersonate(u.id)">
            <AppIcon name="eye" /><span>{{ t("viewAsUser") }}</span></button
          ><button
            v-if="!u.isAdmin"
            class="danger"
            @click="openAction('delete', u)"
          >
            <AppIcon name="trash" /><span>{{ t("delete") }}</span>
          </button>
        </div>
      </article>
    </section>
    <RecommendationCatalogPanel
      v-if="recommendationRun"
      :status="recommendationRun"
      @run="runRecommendationCatalog"
    />
    <section class="panel server-panel">
      <div class="section-heading">
        <div>
          <h2>{{ t("serverStatus") }}</h2>
          <p>
            {{ healthyServices }}/{{ services.length }}
            {{ t("servicesHealthy") }}
          </p>
        </div>
      </div>
      <div class="server-services">
        <div v-for="[k, v] in services" :key="k">
          <span
            :class="[
              'service-icon',
              v.healthy ? 'healthy' : v.configured ? 'degraded' : 'off',
            ]"
            ><AppIcon :name="v.healthy ? 'check' : 'alert'" :size="15" /></span
          ><b>{{ serviceName(k) }}</b
          ><small>{{ v.healthy ? t("healthy") : v.message }}</small>
        </div>
      </div>
      <div class="server-facts">
        <p>
          <b>TMDB</b>
          {{
            state.config.tmdbConfigured ? t("configured") : t("notConfigured")
          }}
        </p>
        <p>
          <b>{{ t("stored") }}</b> {{ state.counts.metadata }}
          {{ t("storedDocuments") }} · {{ state.counts.image_assets }}
          {{ t("storedArtwork") }} · {{ state.counts.progress }}
          {{ t("storedProgress") }}
        </p>
      </div>
      <button class="danger-outline" @click="confirmingMetadata = true">
        <AppIcon name="trash" />{{ t("clear") }}
      </button>
    </section>
  </section>
  <AdminActionDialog
    v-if="action"
    v-model="action.value"
    :type="action.type"
    :username="action.user.username"
    :busy="busy"
    @close="action = null"
    @confirm="confirmAction"
  />
  <ConfirmMetadataDialog
    v-if="confirmingMetadata"
    @close="confirmingMetadata = false"
    @confirm="clearMetadata"
  />
</template>
