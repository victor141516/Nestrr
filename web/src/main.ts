import { createApp } from "vue";
import App from "./App.vue";
import { router } from "./app/router";
import "./styles/index.css";
import { initializeTheme } from "./shared/theme";
import { createToast, reportErrors, toastKey } from "./shared/toast";

initializeTheme();

const toast = createToast();
const app = createApp(App);
app.config.errorHandler = reportErrors(toast);
app.provide(toastKey, toast).use(router).mount("#app");
