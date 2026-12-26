import { createApp } from "vue";
import App from "./App.vue";
import { router } from "./app/router";
import "./styles/index.css";
import { errorMessage } from "./shared/errorMessage";
import { initializeTheme } from "./shared/theme";
import { createToast, toastKey } from "./shared/toast";

initializeTheme();

const toast = createToast();
const app = createApp(App);
app.config.errorHandler = (reason) => {
  console.error(reason);
  toast.flash(errorMessage(reason));
};
app.provide(toastKey, toast).use(router).mount("#app");
