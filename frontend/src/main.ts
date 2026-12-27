import App from "@/App.vue";
import { registerPlugins } from "@/plugins";
import { createApp } from "vue";

import "./app.css";

const app = createApp(App);
registerPlugins(app).then(() => app.mount("#app"));
