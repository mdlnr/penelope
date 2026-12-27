import { i18n } from "@/i18n";
import router from "@/router";
import { createPinia } from "pinia";
import type { App } from "vue";

import registerConstants from "./constants";

if (import.meta.env.VITE_ENV === "local" && import.meta.env.VITE_LOG_LEVEL === "trace") {
  const { fetch: originalFetch } = window;
  window.fetch = async (input: RequestInfo | URL, init?: RequestInit): Promise<Response> => {
    const response = await originalFetch(input, init);

    console.groupCollapsed("Starting Request", init?.method ?? "GET", input);
    console.time("Duration");
    try {
      const contentType = response.headers.get("Content-Type");
      if (contentType) {
        const jsonTypes = ["application/json", "application/problem+json"];
        const isJSON = jsonTypes.some((type) => contentType.toLowerCase().startsWith(type));

        let body;
        if (isJSON) {
          body = await response.clone().json();
        } else {
          body = await response.clone().text();
        }
        console.log("Response", response.statusText, `(${response.status})`, "Body:", JSON.stringify(body, null, 2));
      }
    } catch (error) {
      console.error(error);
    }
    console.timeEnd("Duration");
    console.groupEnd();

    return response;
  };
}

export async function registerPlugins(app: App) {
  // Install the mock before the router starts the normal sign-in flow.
  if (import.meta.env.MODE === "mock") {
    const { createMockFetch } = await import("@/mocks/api");
    const scenario = new URLSearchParams(location.search).get("scenario");
    window.fetch = createMockFetch({ scenario, delay: 90 });
  }

  registerConstants(app);
  app.use(i18n).use(createPinia()).use(router);
}
