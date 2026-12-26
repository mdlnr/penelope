import "@company/ui/styles.css";
import type { Preview } from "@storybook/vue3-vite";

import "./preview.css";

export default {
  globalTypes: {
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
  initialGlobals: { theme: "light" },
  decorators: [
    (story, { globals }) => {
      document.documentElement.dataset.theme = globals.theme;
      return story();
    },
  ],
  parameters: {
    backgrounds: { disable: true },
    options: { storySort: { order: ["Foundations", "Components", "Patterns"] } },
  },
} satisfies Preview;
