import { UiLocaleProvider } from "@company/ui";
import "@company/ui/styles.css";
import type { Preview } from "@storybook/vue3-vite";
import { computed } from "vue";

import "./preview.css";
import { pseudo } from "./pseudo";

export default {
  globalTypes: {
    locale: {
      description: "Language for shared component text",
      toolbar: {
        icon: "globe",
        items: [
          { value: "en", title: "English" },
          { value: "de", title: "Deutsch" },
          { value: "pseudo", title: "Pseudo (expanded)" },
        ],
        dynamicTitle: true,
      },
    },
    theme: {
      toolbar: {
        icon: "paintbrush",
        items: [
          { value: "light", title: "Light" },
          { value: "dark", title: "Dark" },
        ],
        dynamicTitle: true,
      },
    },
  },
  initialGlobals: { theme: "light", locale: "en" },
  decorators: [
    (_story, { globals }) => {
      document.documentElement.dataset.theme = globals.theme;
      document.documentElement.lang = globals.locale === "de" ? "de" : "en";
      return {
        components: { UiLocaleProvider },
        setup: () => ({
          locale: computed(() => (globals.locale === "de" ? "de" : "en")),
          messages: computed(() => (globals.locale === "pseudo" ? pseudo : undefined)),
        }),
        template: '<UiLocaleProvider :locale="locale" :messages="messages"><story /></UiLocaleProvider>',
      };
    },
  ],
  parameters: {
    backgrounds: { disable: true },
    options: { storySort: { order: ["Foundations", "Components", "Patterns"] } },
  },
} satisfies Preview;
